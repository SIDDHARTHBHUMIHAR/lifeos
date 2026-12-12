package httpapi

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (a *testAPI) upload(filename string, content []byte, noteID string) *httptest.ResponseRecorder {
	a.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if noteID != "" {
		_ = w.WriteField("note_id", noteID)
	}
	fw, _ := w.CreateFormFile("file", filename)
	_, _ = fw.Write(content)
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/v1/knowledge/documents", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(a.cookie)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a *testAPI) get(path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.AddCookie(a.cookie)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

var pdf = append([]byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n"), bytes.Repeat([]byte("x"), 2000)...)

func TestDocuments(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("docs@example.com")
	note := api.do("POST", "/api/v1/knowledge/notes", map[string]any{"title": "Tax 2026"}).data()

	rec := api.upload("../../etc/Form 16 \"FY26\".pdf", pdf, note["id"].(string))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	doc = decodeData(t, rec.Body.Bytes())
	if doc["content_type"] != "application/pdf" || doc["filename"] != "Form 16 FY26.pdf" || doc["note_id"] != note["id"] || doc["size_bytes"] != float64(len(pdf)) {
		t.Fatalf("document: %v", doc)
	}
	id := doc["id"].(string)

	// The file landed in a server-generated location, not anywhere the filename suggested.
	var key string
	api.db.Raw("SELECT storage_key FROM documents WHERE id = ?", id).Row().Scan(&key)
	if _, err := os.Stat(filepath.Join(api.cfg.Storage.Dir, key)); err != nil || strings.Contains(key, "..") {
		t.Fatalf("stored at %q: %v", key, err)
	}

	// Download: same bytes, safe headers, range requests work.
	get := api.get("/api/v1/knowledge/documents/"+id+"/content", nil)
	if get.Code != 200 || !bytes.Equal(get.Body.Bytes(), pdf) {
		t.Fatalf("download: %d (%d bytes)", get.Code, get.Body.Len())
	}
	h := get.Header()
	if h.Get("Content-Type") != "application/pdf" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
		t.Errorf("headers: %v", h)
	}
	if r := api.get("/api/v1/knowledge/documents/"+id+"/content?download=1", nil); !strings.HasPrefix(r.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("download=1 should force attachment: %v", r.Header())
	}
	if r := api.get("/api/v1/knowledge/documents/"+id+"/content", map[string]string{"Range": "bytes=0-4"}); r.Code != http.StatusPartialContent || r.Body.String() != "%PDF-" {
		t.Errorf("range: %d %q", r.Code, r.Body.String())
	}

	// Rejected: HTML disguised as PDF, SVG, empty, oversize; quota enforced.
	for name, content := range map[string][]byte{
		"evil.pdf": []byte("<html><script>alert(1)</script></html>"),
		"logo.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"bin.pdf":  {0x7f, 'E', 'L', 'F', 0, 0, 0},
	} {
		if r := api.upload(name, content, ""); r.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s accepted: %d %s", name, r.Code, r.Body.String())
		}
	}
	if r := api.upload("empty.txt", nil, ""); r.Code != 422 {
		t.Errorf("empty file: %d", r.Code)
	}
	big := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("a"), 1<<20+10)...)
	if r := api.upload("big.pdf", big, ""); r.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize: %d %s", r.Code, r.Body.String())
	}
	almost := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("a"), 1<<20-100)...)
	api.upload("a.pdf", almost, "")
	if r := api.upload("b.pdf", almost, ""); r.Code != http.StatusInsufficientStorage {
		t.Errorf("quota (2 MB) not enforced: %d", r.Code)
	}
	var files int
	filepath.Walk(api.cfg.Storage.Dir, func(_ string, info os.FileInfo, _ error) error {
		if info != nil && !info.IsDir() {
			files++
		}
		return nil
	})
	if files != 2 {
		t.Errorf("files on disk = %d, want 2 (rejected uploads must leave nothing)", files)
	}

	// Listing, search, attachment to notes.
	if list := api.do("GET", "/api/v1/knowledge/documents?note_id="+note["id"].(string), nil).body["data"].([]any); len(list) != 1 {
		t.Errorf("note attachments: %v", list)
	}
	if hits := api.do("GET", "/api/v1/knowledge/search?q=form", nil).body["data"].([]any); len(hits) != 1 || hits[0].(map[string]any)["kind"] != "document" {
		t.Errorf("document search: %v", hits)
	}

	// Isolation.
	other := api.as()
	other.register("doc-thief@example.com")
	if r := other.get("/api/v1/knowledge/documents/"+id+"/content", nil); r.Code != http.StatusNotFound {
		t.Errorf("other user downloaded a document: %d", r.Code)
	}

	// Delete removes the row and the file.
	if r := api.do("DELETE", "/api/v1/knowledge/documents/"+id, nil); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d", r.status)
	}
	if _, err := os.Stat(filepath.Join(api.cfg.Storage.Dir, key)); !os.IsNotExist(err) {
		t.Errorf("file still on disk after delete")
	}
	u := api.do("GET", "/api/v1/knowledge/documents/usage", nil).data()
	if u["quota_bytes"] != float64(2<<20) || u["used_bytes"] != float64(len(almost)) {
		t.Errorf("usage: %v", u)
	}
}

func decodeData(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	return env.Data
}
