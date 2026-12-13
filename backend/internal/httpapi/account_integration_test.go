package httpapi

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccountExportAndDeletion(t *testing.T) {
	api := newIntegrationAPI(t)
	uid := api.register("leaving@example.com")
	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Secret plan"})
	api.do("POST", "/api/v1/knowledge/notes", map[string]any{"title": "Diary", "body": "dear diary"})
	if r := api.upload("passport.pdf", []byte("%PDF-1.4 fake passport"), ""); r.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", r.Code, r.Body)
	}
	var conv string
	api.db.Raw(`INSERT INTO ai_conversations (user_id, title) VALUES (?, 'Chat') RETURNING id`, uid).Scan(&conv)
	api.db.Exec(`INSERT INTO ai_messages (conversation_id, role, content) VALUES (?, 'user', 'hello assistant')`, conv)
	api.db.Exec(`INSERT INTO integrations (user_id, provider, status, external_account_id, external_account_name) VALUES (?, 'leetcode', 'active', 'me', 'me')`, uid)

	other := api.as()
	otherID := other.register("staying@example.com")
	other.do("POST", "/api/v1/tasks", map[string]any{"title": "Other person's task"})

	// Export: a ZIP with the user's data, their files, and no secrets.
	r := api.get("/api/v1/users/me/export", nil)
	if r.Code != 200 || r.Header().Get("Content-Type") != "application/zip" || !strings.Contains(r.Header().Get("Content-Disposition"), "lifeos-export-") {
		t.Fatalf("export: %d %v", r.Code, r.Header())
	}
	zr, err := zip.NewReader(bytes.NewReader(r.Body.Bytes()), int64(r.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	for name, want := range map[string]string{
		"data/tasks.json": "Secret plan", "data/notes.json": "dear diary", "data/ai_messages.json": "hello assistant",
		"data/users.json": "leaving@example.com", "data/integrations.json": "leetcode", "README.txt": "Left out on purpose",
	} {
		if !strings.Contains(files[name], want) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
	var gotFile bool
	for name, body := range files {
		if strings.HasPrefix(name, "files/") && strings.HasSuffix(name, "-passport.pdf") && strings.HasPrefix(body, "%PDF-1.4 fake passport") {
			gotFile = true
		}
	}
	if !gotFile {
		t.Error("uploaded document missing from export")
	}
	all := strings.Join(func() []string {
		var v []string
		for _, b := range files {
			v = append(v, b)
		}
		return v
	}(), "\n")
	for _, leak := range []string{"password_hash", "token_hash", "ciphertext", "Other person's task", "staying@example.com"} {
		if strings.Contains(all, leak) {
			t.Errorf("export leaks %q", leak)
		}
	}
	if _, ok := files["data/integration_credentials.json"]; ok {
		t.Error("encrypted credentials exported")
	}

	// Deletion needs the password.
	if r := api.do("DELETE", "/api/v1/users/me", map[string]any{"password": "wrong-password-123"}); r.status != http.StatusForbidden || r.errorCode() != "confirmation_failed" {
		t.Fatalf("wrong password: %d %v", r.status, r.body)
	}
	if r := api.do("GET", "/api/v1/users/me", nil); r.status != 200 {
		t.Fatal("account gone after a refused deletion")
	}
	userDir := filepath.Join(api.cfg.Storage.Dir, uid.String())
	if _, err := os.Stat(userDir); err != nil {
		t.Fatalf("expected stored files before deletion: %v", err)
	}

	if r := api.do("DELETE", "/api/v1/users/me", map[string]any{"password": "a-long-password"}); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	// The old cookie stops working at once, even though the session was cached in Redis.
	if r := api.do("GET", "/api/v1/users/me", nil); r.status != http.StatusUnauthorized {
		t.Errorf("deleted account's session still works: %d", r.status)
	}
	var left int64
	var tables []string
	api.db.Raw(`SELECT table_name FROM information_schema.columns WHERE column_name = 'user_id' AND table_schema = current_schema()
		AND table_name IN (SELECT table_name FROM information_schema.tables WHERE table_type = 'BASE TABLE')`).Scan(&tables)
	for _, tb := range tables {
		var n int64
		api.db.Raw(`SELECT count(*) FROM `+tb+` WHERE user_id = ?`, uid).Scan(&n)
		if n > 0 {
			t.Errorf("%s still has %d rows of the deleted user", tb, n)
		}
		left += n
	}
	var users int64
	api.db.Raw(`SELECT count(*) FROM users WHERE id = ?`, uid).Scan(&users)
	if users != 0 {
		t.Error("user row survived")
	}
	if _, err := os.Stat(userDir); !os.IsNotExist(err) {
		t.Errorf("stored files survived: %v", err)
	}
	// Everyone else is untouched.
	if r := other.do("GET", "/api/v1/tasks", nil); r.status != 200 || len(r.body["data"].([]any)) != 1 {
		t.Errorf("other user affected: %v", r.body)
	}
	_ = otherID

	// Accounts created through GitHub have no password: they confirm with their email.
	gh := api.as()
	ghID := gh.register("github-only@example.com")
	api.db.Exec(`UPDATE users SET password_hash = NULL WHERE id = ?`, ghID)
	if r := gh.do("DELETE", "/api/v1/users/me", map[string]any{"email": "someone@else.com"}); r.status != http.StatusForbidden {
		t.Errorf("wrong email accepted: %d", r.status)
	}
	if r := gh.do("DELETE", "/api/v1/users/me", map[string]any{"email": " GitHub-Only@example.com "}); r.status != http.StatusNoContent {
		t.Errorf("email confirmation: %d %v", r.status, r.body)
	}
}
