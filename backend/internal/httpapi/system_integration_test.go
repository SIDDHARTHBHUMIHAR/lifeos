package httpapi

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/middleware"
	"github.com/siddharth/lifeos/backend/internal/modules/system"
)

func TestErrorTrackingAndAlerts(t *testing.T) {
	api := newIntegrationAPI(t)
	owner := api.register("owner@example.com") // the first account owns the installation
	other := api.as()
	other.register("guest@example.com")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Server errors and panics are recorded, grouped, and scrubbed of ids and emails.
	svc := system.NewService(api.db, nil, api.notifications, log)
	r := gin.New()
	r.Use(svc.Middleware(), middleware.Recovery(log))
	r.GET("/boom", func(c *gin.Context) { panic("nil map for user 4f0c3b0e-1b2a-4c3d-9e8f-0a1b2c3d4e5f") })
	r.GET("/fail", func(c *gin.Context) {
		_ = c.Error(errors.New("db timeout for mona@example.com"))
		c.Status(http.StatusInternalServerError)
	})
	for i := 0; i < 3; i++ {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/boom", nil))
	}
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/fail", nil))

	// Browser errors come in through the API, without query strings.
	if rr := api.do("POST", "/api/v1/client-errors", map[string]any{"message": "TypeError: x is undefined", "path": "/tasks?token=secret"}); rr.status != http.StatusNoContent {
		t.Fatalf("client error: %d", rr.status)
	}

	st := api.do("GET", "/api/v1/system", nil)
	if st.status != 200 {
		t.Fatalf("owner status: %d %v", st.status, st.body)
	}
	byRoute := map[string]map[string]any{}
	for _, e := range st.data()["errors"].([]any) {
		m := e.(map[string]any)
		byRoute[m["route"].(string)] = m
	}
	if b := byRoute["GET /boom"]; b == nil || b["count"] != float64(3) || !strings.Contains(b["message"].(string), "panic: nil map for user <id>") {
		t.Errorf("panic event: %v", b)
	}
	if f := byRoute["GET /fail"]; f == nil || strings.Contains(f["message"].(string), "mona@") || !strings.Contains(f["message"].(string), "<email>") {
		t.Errorf("error event not scrubbed: %v", f)
	}
	if w := byRoute["page /tasks"]; w == nil || w["source"] != "web" {
		t.Errorf("browser error: %v (routes %v)", w, byRoute)
	}
	// Only the owner sees it (others get a 404, as if it didn't exist).
	if rr := other.do("GET", "/api/v1/system", nil); rr.status != http.StatusNotFound {
		t.Errorf("non-owner saw system page: %d", rr.status)
	}

	// Alertmanager webhook: wrong token refused; a firing alert notifies the owner only.
	hook := svc.AlertWebhook("hook-secret")
	payload := `{"alerts":[{"status":"firing","labels":{"alertname":"DiskSpaceLow","severity":"critical"},
		"annotations":{"summary":"Disk almost full","description":"Only 4% free on /"},"startsAt":"2026-12-13T10:00:00Z","fingerprint":"abc"}]}`
	rec := httptest.NewRecorder()
	hook.ServeHTTP(rec, func() *http.Request {
		q := httptest.NewRequest("POST", "/alerts", bytes.NewBufferString(payload))
		q.Header.Set("Authorization", "Bearer wrong")
		return q
	}())
	if rec.Code != http.StatusForbidden {
		t.Errorf("wrong token: %d", rec.Code)
	}
	for i := 0; i < 2; i++ { // Alertmanager repeats notifications; they're deduplicated
		rec = httptest.NewRecorder()
		q := httptest.NewRequest("POST", "/alerts", bytes.NewBufferString(payload))
		q.Header.Set("Authorization", "Bearer hook-secret")
		hook.ServeHTTP(rec, q)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("webhook: %d %s", rec.Code, rec.Body)
		}
	}
	var titles []string
	api.db.Raw(`SELECT title FROM notifications WHERE user_id = ? AND kind = 'system_alert'`, owner).Scan(&titles)
	if len(titles) != 1 || titles[0] != "Alert: Disk almost full" {
		t.Errorf("owner alert notifications: %v", titles)
	}
	var others int64
	api.db.Raw(`SELECT count(*) FROM notifications WHERE kind = 'system_alert' AND user_id <> ?`, owner).Scan(&others)
	if others != 0 {
		t.Errorf("alert sent to non-owners: %d", others)
	}
}
