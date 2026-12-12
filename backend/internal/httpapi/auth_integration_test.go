package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/platform/cache"
	"github.com/siddharth/lifeos/backend/internal/platform/database"
	"github.com/siddharth/lifeos/backend/migrations"
)

// Integration tests run against real Postgres and Redis when TEST_DATABASE_URL and
// TEST_REDIS_URL are set (see `make test-integration`). They wipe both, so never point them at real data.

const testOrigin = "http://localhost:3000"

type testAPI struct {
	t      *testing.T
	router *gin.Engine
	cookie *http.Cookie
}

func newIntegrationAPI(t *testing.T) *testAPI {
	t.Helper()
	dbURL, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_REDIS_URL not set")
	}
	ctx := context.Background()

	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	goose.SetBaseFS(migrations.FS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec("TRUNCATE users CASCADE"); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Env:      "test",
		HTTP:     config.HTTPConfig{AllowedOrigins: []string{testOrigin}},
		Database: config.DatabaseConfig{URL: dbURL, MaxOpenConns: 5, MaxIdleConns: 1, ConnMaxLifetime: time.Minute},
		Auth:     config.AuthConfig{SessionTTL: time.Hour, CookieName: "lifeos_session"},
	}
	db, err := database.Connect(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	rdb, err := cache.Connect(ctx, redisURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rdb.Close()
		if s, err := db.DB(); err == nil {
			_ = s.Close()
		}
	})

	gin.SetMode(gin.TestMode)
	return &testAPI{t: t, router: NewRouter(Deps{
		Config: cfg,
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:     db,
		Redis:  rdb,
	})}
}

type apiResponse struct {
	status int
	body   map[string]any
	header http.Header
}

func (a *testAPI) do(method, path string, body any) apiResponse {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testOrigin)
	if a.cookie != nil {
		req.AddCookie(a.cookie)
	}
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)

	for _, c := range w.Result().Cookies() {
		if c.Name == "lifeos_session" {
			if c.MaxAge < 0 {
				a.cookie = nil
			} else {
				a.cookie = c
			}
		}
	}
	res := apiResponse{status: w.Code, header: w.Header()}
	_ = json.Unmarshal(w.Body.Bytes(), &res.body)
	return res
}

func (r apiResponse) errorCode() string {
	e, _ := r.body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func (r apiResponse) data() map[string]any {
	d, _ := r.body["data"].(map[string]any)
	return d
}

func TestAuthFlow(t *testing.T) {
	api := newIntegrationAPI(t)
	creds := map[string]string{"email": "Ada@Example.com", "password": "a-long-password", "display_name": " Ada "}

	if r := api.do("GET", "/api/v1/users/me", nil); r.status != http.StatusUnauthorized {
		t.Fatalf("me before login: status %d", r.status)
	}

	r := api.do("POST", "/api/v1/auth/register", creds)
	if r.status != http.StatusCreated {
		t.Fatalf("register: status %d body %v", r.status, r.body)
	}
	if api.cookie == nil || !api.cookie.HttpOnly || api.cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("register must set an HttpOnly SameSite=Lax session cookie, got %+v", api.cookie)
	}
	if d := r.data(); d["email"] != "ada@example.com" || d["display_name"] != "Ada" || d["password_hash"] != nil {
		t.Errorf("register response: %v", d)
	}

	r = api.do("GET", "/api/v1/users/me", nil)
	if r.status != http.StatusOK || r.data()["email"] != "ada@example.com" {
		t.Fatalf("me after register: %d %v", r.status, r.body)
	}
	if p, _ := r.data()["profile"].(map[string]any); p["timezone"] != "UTC" {
		t.Errorf("default profile missing: %v", r.data())
	}

	r = api.do("PATCH", "/api/v1/users/me", map[string]any{"timezone": "Asia/Kolkata", "display_name": "Ada L"})
	if p, _ := r.data()["profile"].(map[string]any); r.status != http.StatusOK || p["timezone"] != "Asia/Kolkata" || r.data()["display_name"] != "Ada L" {
		t.Fatalf("update profile: %d %v", r.status, r.body)
	}
	if r := api.do("PATCH", "/api/v1/users/me", map[string]any{"timezone": "Mars/Base"}); r.status != 422 {
		t.Errorf("invalid timezone: status %d", r.status)
	}

	if r := api.do("POST", "/api/v1/auth/register", creds); r.status != http.StatusConflict || r.errorCode() != "email_taken" {
		t.Errorf("duplicate register: %d %v", r.status, r.body)
	}

	stolen := api.cookie
	if r := api.do("POST", "/api/v1/auth/logout", nil); r.status != http.StatusNoContent || api.cookie != nil {
		t.Fatalf("logout: status %d cookie %v", r.status, api.cookie)
	}
	api.cookie = stolen
	if r := api.do("GET", "/api/v1/users/me", nil); r.status != http.StatusUnauthorized {
		t.Fatalf("revoked session still works: status %d", r.status)
	}
	api.cookie = nil

	if r := api.do("POST", "/api/v1/auth/login", map[string]string{"email": "ada@example.com", "password": "wrong-password"}); r.status != http.StatusUnauthorized || r.errorCode() != "invalid_credentials" {
		t.Errorf("wrong password: %d %v", r.status, r.body)
	}
	if r := api.do("POST", "/api/v1/auth/login", map[string]string{"email": "nobody@example.com", "password": "whatever-123"}); r.errorCode() != "invalid_credentials" {
		t.Errorf("unknown email must look like a wrong password: %v", r.body)
	}
	if r := api.do("POST", "/api/v1/auth/login", map[string]string{"email": "ADA@example.com", "password": "a-long-password"}); r.status != http.StatusOK || api.cookie == nil {
		t.Fatalf("login: %d %v", r.status, r.body)
	}
	if r := api.do("GET", "/api/v1/users/me", nil); r.status != http.StatusOK {
		t.Fatalf("me after login: %d", r.status)
	}
}

func TestRegisterValidation(t *testing.T) {
	api := newIntegrationAPI(t)
	r := api.do("POST", "/api/v1/auth/register", map[string]string{"email": "not-an-email", "password": "short"})
	if r.status != 422 || r.errorCode() != "validation_failed" {
		t.Fatalf("status %d body %v", r.status, r.body)
	}
	details, _ := r.body["error"].(map[string]any)["details"].(map[string]any)
	for _, field := range []string{"email", "password", "display_name"} {
		if _, ok := details[field]; !ok {
			t.Errorf("missing validation detail for %q: %v", field, details)
		}
	}
}

func TestCrossOriginWritesAreRejected(t *testing.T) {
	api := newIntegrationAPI(t)
	req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBufferString(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	api.router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", w.Code)
	}
}

func TestLoginIsRateLimitedPerEmail(t *testing.T) {
	api := newIntegrationAPI(t)
	bad := map[string]string{"email": "target@example.com", "password": "guess-guess"}
	for i := 0; i < 10; i++ {
		if r := api.do("POST", "/api/v1/auth/login", bad); r.status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status %d", i+1, r.status)
		}
	}
	r := api.do("POST", "/api/v1/auth/login", bad)
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("11th attempt: status %d, Retry-After %q", r.status, r.header.Get("Retry-After"))
	}
}
