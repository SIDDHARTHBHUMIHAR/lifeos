package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/drops"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

type part struct{ field, filename, contentType, body string }

// drop sends multipart parts with the session (browser) or a token (iPhone Shortcut: no
// cookie, no Origin).
func (a *testAPI) drop(token string, parts ...part) apiResponse {
	a.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		if p.filename == "" && p.contentType == "" {
			_ = w.WriteField(p.field, p.body)
			continue
		}
		h := make(map[string][]string)
		h["Content-Disposition"] = []string{`form-data; name="` + p.field + `"; filename="` + p.filename + `"`}
		if p.contentType != "" {
			h["Content-Type"] = []string{p.contentType}
		}
		fw, _ := w.CreatePart(h)
		_, _ = io.WriteString(fw, p.body)
	}
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/v1/drops", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", "Shortcuts/1.0")
	} else {
		req.Header.Set("Origin", testOrigin)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14; Pixel 8)")
		if a.cookie != nil {
			req.AddCookie(a.cookie)
		}
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	var out apiResponse
	out.status = rec.Code
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func TestDrop(t *testing.T) {
	api := newIntegrationAPIWith(t, func(cfg *config.Config, _ *gorm.DB, _ notify.Notifier) []integrations.Provider {
		cfg.Storage.DropMaxFileMB, cfg.Storage.DropQuotaMB, cfg.Storage.DropTTLDays = 1, 2, 7
		return nil
	})
	api.register("drop@example.com")

	// From the Android phone (browser session): a photo and a caption in one share.
	r := api.drop("", part{"files", "IMG_0042.jpg", "image/jpeg", "\xff\xd8\xff fake jpeg"}, part{"text", "", "", "Look at this"})
	if r.status != http.StatusCreated || len(r.body["data"].([]any)) != 2 {
		t.Fatalf("share: %d %v", r.status, r.body)
	}
	photo := r.body["data"].([]any)[0].(map[string]any)
	if photo["device"] != "Android phone" || photo["filename"] != "IMG_0042.jpg" || photo["kind"] != "file" || photo["expires_at"] == nil {
		t.Fatalf("photo: %v", photo)
	}

	// From the laptop: a link as JSON.
	if r := api.do("POST", "/api/v1/drops", map[string]any{"text": "https://example.com/article"}); r.status != http.StatusCreated {
		t.Fatalf("text: %d %v", r.status, r.body)
	}

	// From the iPhone Shortcut: a token with drop:write. Text from the share sheet arrives as
	// "Text.txt" and becomes a text drop; a real file keeps its name; paths are stripped.
	secret := api.do("POST", "/api/v1/tokens", map[string]any{"name": "iPhone", "scopes": []string{"drop:write"}}).data()["secret"].(string)
	r = api.drop(secret, part{"file", "Text.txt", "text/plain", "Meeting at 5, room 204"})
	if d := r.body["data"].([]any)[0].(map[string]any); r.status != http.StatusCreated || d["kind"] != "text" || d["text"] != "Meeting at 5, room 204" || d["device"] != "iPhone" {
		t.Fatalf("iPhone text: %d %v", r.status, r.body)
	}
	r = api.drop(secret, part{"file", "../../etc/Report Q4.pdf", "application/pdf", "%PDF-1.4 report"})
	report := r.body["data"].([]any)[0].(map[string]any)
	if report["filename"] != "Report Q4.pdf" || report["content_type"] != "application/pdf" {
		t.Fatalf("iPhone file: %v", report)
	}

	// A Fitness token can't drop; no token and no session can't either.
	health := api.do("POST", "/api/v1/tokens", map[string]any{"name": "Health", "scopes": []string{"health:write"}}).data()["secret"].(string)
	if r := api.drop(health, part{"file", "x.bin", "", "x"}); r.status != http.StatusUnauthorized {
		t.Fatalf("health token dropped: %d", r.status)
	}
	if r := api.as().drop("", part{"file", "x.bin", "", "x"}); r.status != http.StatusUnauthorized {
		t.Fatalf("anonymous drop: %d", r.status)
	}

	list := api.do("GET", "/api/v1/drops", nil).data()
	if items := list["items"].([]any); len(items) != 5 || list["ttl_days"] != float64(7) || list["max_file_bytes"] != float64(1<<20) {
		t.Fatalf("list: %v", list)
	}

	// Downloads are attachments with a sandbox, whatever the file is.
	rec := api.get("/api/v1/drops/"+report["id"].(string)+"/content", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4 report" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("download: %d %v", rec.Code, rec.Header())
	}
	if rec := api.get("/api/v1/drops/"+photo["id"].(string)+"/content?inline=1", nil); !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("photo preview: %v", rec.Header())
	}

	// Limits: one file over 1 MB; then the 2 MB total.
	big := strings.Repeat("x", 1<<20+10)
	if r := api.drop("", part{"file", "big.bin", "", big}); r.status != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large: %d %v", r.status, r.body)
	}
	almost := strings.Repeat("y", 1<<20-100)
	api.drop("", part{"file", "a.bin", "", almost})
	api.drop("", part{"file", "b.bin", "", almost})
	if r := api.drop("", part{"file", "c.bin", "", almost}); r.status != http.StatusInsufficientStorage {
		t.Fatalf("quota: %d %v", r.status, r.body)
	}

	// Someone else sees nothing and can't download.
	other := api.as()
	other.register("not-me@example.com")
	if items := other.do("GET", "/api/v1/drops", nil).data()["items"].([]any); len(items) != 0 {
		t.Fatalf("leaked: %v", items)
	}
	if rec := other.get("/api/v1/drops/"+report["id"].(string)+"/content", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other user's download: %d", rec.Code)
	}

	// Keep stops expiry; expired drops (and their files) are cleaned up.
	if k := api.do("PUT", "/api/v1/drops/"+report["id"].(string)+"/keep", map[string]any{"keep": true}).data(); k["expires_at"] != nil {
		t.Fatalf("keep: %v", k)
	}
	api.db.Exec(`UPDATE drops SET expires_at = now() - interval '1 minute' WHERE expires_at IS NOT NULL`)
	store, _ := storage.NewLocal(api.cfg.Storage.Dir)
	n, err := drops.NewService(api.db, store, nil, drops.LimitsFrom(api.cfg.Storage), slog.New(slog.NewTextHandler(io.Discard, nil))).Cleanup(context.Background())
	if err != nil || n != 6 {
		t.Fatalf("cleanup: %d %v", n, err)
	}
	if rec := api.get("/api/v1/drops/"+photo["id"].(string)+"/content", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expired photo still downloadable: %d", rec.Code)
	}
	items := api.do("GET", "/api/v1/drops", nil).data()["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != report["id"] {
		t.Fatalf("after cleanup: %v", items)
	}
	// Deleting removes the file too.
	if r := api.do("DELETE", "/api/v1/drops/"+report["id"].(string), nil); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d", r.status)
	}
	if u := api.do("GET", "/api/v1/drops", nil).data()["used_bytes"]; u != float64(0) {
		t.Fatalf("usage after delete: %v", u)
	}
}
