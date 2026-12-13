// Package account implements the user's data rights (SOP §13): exporting everything LifeOS
// holds about them, and deleting their account with all of it.
package account

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/modules/auth"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

// redact lists columns never included in an export: credentials and internal secrets.
var redact = map[string][]string{
	"users":              {"password_hash"},
	"sessions":           {"token_hash"},
	"api_tokens":         {"token_hash"},
	"push_subscriptions": {"endpoint", "p256dh", "auth"},
	"notifications":      {"dedupe_key"},
}

// skip lists user-owned tables left out entirely (encrypted tokens are useless outside this
// server and would only leak ciphertext).
var skip = map[string]bool{"integration_credentials": true}

type Service struct {
	db           *gorm.DB
	auth         *auth.Service
	integrations *integrations.Service
	store        storage.Store
	log          *slog.Logger
}

func NewService(db *gorm.DB, a *auth.Service, i *integrations.Service, s storage.Store, log *slog.Logger) *Service {
	return &Service{db: db, auth: a, integrations: i, store: s, log: log}
}

// userTables lists every base table with a user_id column, found from the schema so new
// modules are exported without anyone remembering to add them.
func (s *Service) userTables(ctx context.Context) ([]string, error) {
	var names []string
	err := s.db.WithContext(ctx).Raw(`SELECT c.table_name FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_name = c.table_name AND t.table_schema = c.table_schema
		WHERE c.table_schema = current_schema() AND c.column_name = 'user_id' AND t.table_type = 'BASE TABLE'
		ORDER BY c.table_name`).Scan(&names).Error
	return names, err
}

// Export writes a ZIP: one JSON file per table (rows belonging to the user), the uploaded
// documents under files/, and a README.
func (s *Service) Export(ctx context.Context, userID uuid.UUID, w io.Writer) error {
	zw := zip.NewWriter(w)
	tables, err := s.userTables(ctx)
	if err != nil {
		return err
	}
	queries := map[string]string{
		"users":       `SELECT coalesce(jsonb_agg(to_jsonb(t) %s ORDER BY 1), '[]') FROM users t WHERE id = ?`,
		"ai_messages": `SELECT coalesce(jsonb_agg(to_jsonb(t) %s ORDER BY t.created_at), '[]') FROM ai_messages t JOIN ai_conversations c ON c.id = t.conversation_id WHERE c.user_id = ?`,
	}
	for _, t := range tables {
		if !skip[t] {
			queries[t] = `SELECT coalesce(jsonb_agg(to_jsonb(t) %s), '[]') FROM ` + t + ` t WHERE user_id = ?`
		}
	}
	for table, q := range queries {
		minus := ""
		for _, col := range redact[table] {
			minus += " - '" + col + "'"
		}
		var raw string
		if err := s.db.WithContext(ctx).Raw(fmt.Sprintf(q, minus), userID).Row().Scan(&raw); err != nil {
			return fmt.Errorf("export %s: %w", table, err)
		}
		f, err := zw.Create("data/" + table + ".json")
		if err != nil {
			return err
		}
		var pretty any
		_ = json.Unmarshal([]byte(raw), &pretty)
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		if err := enc.Encode(pretty); err != nil {
			return err
		}
	}

	var docs []struct {
		ID         uuid.UUID
		Filename   string
		StorageKey string
	}
	if err := s.db.WithContext(ctx).Raw(`SELECT id, filename, storage_key FROM documents WHERE user_id = ?`, userID).Scan(&docs).Error; err != nil {
		return err
	}
	for _, d := range docs {
		if s.store == nil {
			break
		}
		src, err := s.store.Open(ctx, d.StorageKey)
		if err != nil {
			s.log.Warn("export: document file missing", "document_id", d.ID)
			continue
		}
		dst, err := zw.Create("files/" + d.ID.String() + "-" + safeName(d.Filename))
		if err == nil {
			_, err = io.Copy(dst, src)
		}
		_ = src.Close() // read-only file; a close error can't lose data
		if err != nil {
			return err
		}
	}

	readme, _ := zw.Create("README.txt")
	fmt.Fprintf(readme, "LifeOS data export, created %s.\n\n"+
		"data/<table>.json  every record of yours in that table, as JSON\n"+
		"files/             the documents you uploaded\n\n"+
		"Left out on purpose: your password hash, session and push-subscription secrets, and the\n"+
		"encrypted tokens of connected services (they only work on the server that made them).\n",
		time.Now().UTC().Format(time.RFC3339))
	return zw.Close()
}

// Delete removes the account and everything in it: connected services are revoked at the
// provider, sessions end (including cached ones), uploaded files are deleted, and the user
// row goes last, which cascades to every table.
func (s *Service) Delete(ctx context.Context, userID uuid.UUID, password, email string) error {
	if err := s.auth.ConfirmOwner(ctx, userID, password, email); err != nil {
		return err
	}
	if list, err := s.integrations.List(ctx, userID); err == nil {
		for _, p := range list {
			if p.Connected {
				if err := s.integrations.Disconnect(ctx, userID, p.Provider); err != nil {
					s.log.Warn("account deletion: disconnect failed", "provider", p.Provider, "error", err)
				}
			}
		}
	}
	if err := s.auth.PurgeSessions(ctx, userID); err != nil {
		return err
	}
	if s.store != nil {
		if err := s.store.DeleteUser(ctx, userID.String()); err != nil {
			return err
		}
	}
	if err := s.db.WithContext(ctx).Exec(`DELETE FROM users WHERE id = ?`, userID).Error; err != nil {
		return err
	}
	s.log.Info("account deleted") // no identifiers: the person asked to be forgotten
	return nil
}

func safeName(n string) string {
	out := []rune{}
	for _, r := range n {
		if r == '/' || r == '\\' || r < 32 {
			r = '_'
		}
		out = append(out, r)
	}
	if len(out) > 120 {
		out = out[:120]
	}
	return string(out)
}
