package config

import (
	"strings"
	"testing"
)

func setBase(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://x")
	t.Setenv("ENCRYPTION_KEYS", "k1:c2VjcmV0LXNlY3JldC1zZWNyZXQtc2VjcmV0LTMyYg==")
}

func TestProductionRefusesUnsafeSettings(t *testing.T) {
	setBase(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://lifeos.example.ts.net")
	t.Setenv("FRONTEND_URL", "https://lifeos.example.ts.net")
	if _, err := Load(); err != nil {
		t.Fatalf("safe production config rejected: %v", err)
	}

	cases := map[string]map[string]string{
		"development key": {"ENCRYPTION_KEYS": "dev:" + devEncryptionKey},
		"insecure cookie": {"SESSION_COOKIE_SECURE": "false"},
		"http origin":     {"CORS_ALLOWED_ORIGINS": "http://lifeos.lan"},
		"look-alike host": {"CORS_ALLOWED_ORIGINS": "http://localhost.evil.example"},
		"http frontend":   {"FRONTEND_URL": "http://lifeos.local"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "unsafe production configuration") {
				t.Errorf("accepted: %v", err)
			}
		})
	}
}

func TestProductionAllowsLocalhostOverHTTP(t *testing.T) {
	setBase(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:8088")
	t.Setenv("FRONTEND_URL", "http://localhost:8088")
	if _, err := Load(); err != nil {
		t.Errorf("local-only install rejected: %v", err)
	}
}

func TestDevelopmentAllowsLocalDefaults(t *testing.T) {
	setBase(t)
	t.Setenv("ENCRYPTION_KEYS", "dev:"+devEncryptionKey)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.CookieSecure || len(cfg.HTTP.TrustedProxies) != 0 {
		t.Errorf("dev defaults: %+v %+v", cfg.Auth, cfg.HTTP)
	}
}
