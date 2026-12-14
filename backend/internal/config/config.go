// Package config loads application configuration from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env      string // development | staging | production
	LogLevel string

	HTTP     HTTPConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Auth     AuthConfig

	// EncryptionKeys seals integration credentials: "id:base64(32 bytes)[,older keys...]".
	EncryptionKeys string
	// SyncInterval is how often each integration is synced in the background.
	SyncInterval time.Duration
	// WorkerConcurrency is the number of jobs a worker process runs in parallel.
	WorkerConcurrency int

	// FrontendURL is where browser redirects (e.g. after OAuth) land.
	FrontendURL string
	GitHub      GitHubConfig
	LeetCode    LeetCodeConfig
	SMTP        SMTPConfig
	Storage     StorageConfig
	AI          AIConfig
	Embed       EmbedConfig
	Push        PushConfig
	// MetricsAddr is the internal listener for Prometheus metrics (e.g. ":9090"); empty: off.
	MetricsAddr string
	// OwnerEmails receive system alerts and see Settings → System; empty: the earliest account.
	OwnerEmails []string
	// AlertWebhookToken authenticates Alertmanager on the internal listener; empty: webhook off.
	AlertWebhookToken string
}

// PushConfig holds the VAPID keys for Web Push (generate with `go run ./cmd/vapidkeys`).
// Push is off when the keys are empty.
type PushConfig struct {
	PublicKey  string
	PrivateKey string
	// Subject identifies the sender to push services: a mailto: or https: URL.
	Subject string
}

func (p PushConfig) Enabled() bool { return p.PublicKey != "" && p.PrivateKey != "" }

// EmbedConfig points at an OpenAI-compatible embeddings endpoint for semantic search
// (decision 29); empty URL: keyword search only.
type EmbedConfig struct {
	URL   string
	Model string
}

// AIConfig selects an OpenAI-compatible chat-completions provider (decision 23). Groq's free
// tier by default; leave AI_API_KEY empty to disable the assistant.
type AIConfig struct {
	BaseURL string
	APIKey  string
	Model   string
	// ReasoningEffort is sent to reasoning models (gpt-oss); empty for models without it.
	ReasoningEffort string
	MessagesPerMin  int
	MessagesPerDay  int
}

func (a AIConfig) Enabled() bool {
	return a.BaseURL != "" && a.Model != "" && (a.APIKey != "" || strings.Contains(a.BaseURL, "localhost"))
}

// StorageConfig controls uploaded documents (local disk, decision 22).
type StorageConfig struct {
	Dir         string
	MaxFileMB   int
	UserQuotaMB int
	// Drop (decision 31): per-file limit, total per user, and days until a drop expires.
	DropMaxFileMB int
	DropQuotaMB   int
	DropTTLDays   int
}

// SMTPConfig configures outgoing email. Leaving Host empty disables email notifications.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLS      string // starttls | tls | none
}

// LeetCodeConfig controls public-profile sync. Manual entry is always available.
type LeetCodeConfig struct {
	SyncEnabled bool
	GraphQLURL  string
}

// GitHubConfig configures the LifeOS GitHub App. Leaving ClientID empty disables GitHub.
type GitHubConfig struct {
	ClientID     string
	ClientSecret string
	AppSlug      string // github.com/apps/<slug>, used for the install link
	CallbackURL  string // must match the GitHub App's callback URL exactly
	APIBaseURL   string
	OAuthBaseURL string
}

func (g GitHubConfig) Enabled() bool { return g.ClientID != "" && g.ClientSecret != "" }

type HTTPConfig struct {
	Port           int
	AllowedOrigins []string
	// TrustedProxies are the CIDRs of reverse proxies whose X-Forwarded-For is believed (for
	// client IPs in rate limits and logs). Empty: requests are taken at face value.
	TrustedProxies  []string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
}

type DatabaseConfig struct {
	URL             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type RedisConfig struct {
	URL string
}

type AuthConfig struct {
	SessionTTL   time.Duration
	CookieName   string
	CookieDomain string // empty = host-only cookie on the API host
	CookieSecure bool
}

func Load() (*Config, error) {
	cfg := &Config{
		Env:      getEnv("APP_ENV", "development"),
		LogLevel: getEnv("LOG_LEVEL", "info"),
		HTTP: HTTPConfig{
			Port:            getEnvInt("API_PORT", 8000),
			AllowedOrigins:  splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")),
			TrustedProxies:  splitCSV(os.Getenv("TRUSTED_PROXIES")),
			ReadTimeout:     getEnvDuration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    getEnvDuration("HTTP_WRITE_TIMEOUT", 15*time.Second),
			ShutdownTimeout: getEnvDuration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),
		},
		Database: DatabaseConfig{
			URL:             os.Getenv("DATABASE_URL"),
			MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 20),
			MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
		},
		Redis: RedisConfig{
			URL: os.Getenv("REDIS_URL"),
		},
	}
	cfg.Auth = AuthConfig{
		SessionTTL:   getEnvDuration("SESSION_TTL", 30*24*time.Hour),
		CookieName:   getEnv("SESSION_COOKIE_NAME", "lifeos_session"),
		CookieDomain: os.Getenv("SESSION_COOKIE_DOMAIN"),
		CookieSecure: getEnvBool("SESSION_COOKIE_SECURE", cfg.Env != "development"),
	}

	cfg.EncryptionKeys = os.Getenv("ENCRYPTION_KEYS")
	cfg.SyncInterval = getEnvDuration("SYNC_INTERVAL", time.Hour)
	cfg.WorkerConcurrency = getEnvInt("WORKER_CONCURRENCY", 10)
	cfg.FrontendURL = strings.TrimRight(getEnv("FRONTEND_URL", "http://localhost:3000"), "/")
	cfg.GitHub = GitHubConfig{
		ClientID:     os.Getenv("GITHUB_APP_CLIENT_ID"),
		ClientSecret: os.Getenv("GITHUB_APP_CLIENT_SECRET"),
		AppSlug:      os.Getenv("GITHUB_APP_SLUG"),
		CallbackURL:  getEnv("GITHUB_APP_CALLBACK_URL", "http://localhost:8000/api/v1/auth/github/callback"),
		APIBaseURL:   strings.TrimRight(getEnv("GITHUB_API_URL", "https://api.github.com"), "/"),
		OAuthBaseURL: strings.TrimRight(getEnv("GITHUB_OAUTH_URL", "https://github.com"), "/"),
	}
	cfg.SMTP = SMTPConfig{
		Host:     os.Getenv("SMTP_HOST"),
		Port:     getEnvInt("SMTP_PORT", 587),
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     getEnv("SMTP_FROM", "LifeOS <notifications@lifeos.local>"),
		TLS:      getEnv("SMTP_TLS", "starttls"),
	}
	if cfg.SMTP.TLS == "none" && cfg.IsProduction() {
		return nil, fmt.Errorf("SMTP_TLS=none is only allowed outside production")
	}
	cfg.Storage = StorageConfig{
		Dir:         getEnv("STORAGE_DIR", "./data/uploads"),
		MaxFileMB:   getEnvInt("STORAGE_MAX_FILE_MB", 20),
		UserQuotaMB: getEnvInt("STORAGE_USER_QUOTA_MB", 1024),
		// Sized for a small disk; raise them in .env when there's room.
		DropMaxFileMB: getEnvInt("DROP_MAX_FILE_MB", 200),
		DropQuotaMB:   getEnvInt("DROP_QUOTA_MB", 3072),
		DropTTLDays:   getEnvInt("DROP_TTL_DAYS", 7),
	}
	cfg.MetricsAddr = os.Getenv("METRICS_ADDR")
	cfg.OwnerEmails = splitCSV(os.Getenv("OWNER_EMAILS"))
	cfg.AlertWebhookToken = os.Getenv("ALERT_WEBHOOK_TOKEN")
	cfg.Push = PushConfig{
		PublicKey:  os.Getenv("VAPID_PUBLIC_KEY"),
		PrivateKey: os.Getenv("VAPID_PRIVATE_KEY"),
		Subject:    getEnv("VAPID_SUBJECT", "mailto:lifeos@example.com"),
	}
	cfg.AI = AIConfig{
		BaseURL: strings.TrimRight(getEnv("AI_BASE_URL", "https://api.groq.com/openai/v1"), "/"),
		APIKey:  os.Getenv("AI_API_KEY"),
		Model:   getEnv("AI_MODEL", "openai/gpt-oss-120b"),
		// gpt-oss thinks before answering; "low" keeps it inside the token budget and the free
		// tier's tokens-per-minute.
		ReasoningEffort: getEnvRaw("AI_REASONING_EFFORT", "low"),
		MessagesPerMin:  getEnvInt("AI_MESSAGES_PER_MINUTE", 4),
		MessagesPerDay:  getEnvInt("AI_MESSAGES_PER_DAY", 150),
	}
	cfg.Embed = EmbedConfig{
		URL:   strings.TrimRight(os.Getenv("EMBED_URL"), "/"),
		Model: getEnv("EMBED_MODEL", "BAAI/bge-small-en-v1.5"),
	}
	cfg.LeetCode = LeetCodeConfig{
		SyncEnabled: getEnvBool("LEETCODE_SYNC_ENABLED", true),
		GraphQLURL:  getEnv("LEETCODE_GRAPHQL_URL", "https://leetcode.com/graphql"),
	}

	if cfg.EncryptionKeys == "" {
		return nil, fmt.Errorf("ENCRYPTION_KEYS is required (generate one with: echo \"k1:$(openssl rand -base64 32)\")")
	}
	if cfg.Database.URL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.Redis.URL == "" {
		return nil, fmt.Errorf("REDIS_URL is required")
	}
	if cfg.IsProduction() {
		if err := cfg.validateProduction(); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// secureOrigin: https, or http on this machine (browsers treat localhost as a secure context,
// so Secure cookies and service workers work there; used by local-only self-hosted installs).
func secureOrigin(o string) bool {
	if strings.HasPrefix(o, "https://") {
		return true
	}
	u, err := url.Parse(o)
	if err != nil || u.Scheme != "http" {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// devEncryptionKey is the key committed in docker-compose.yml/.env.example for development.
const devEncryptionKey = "Z21mB/5lC1tXmCUWd04mHRcpHI/6froBV30sx03kQys="

// validateProduction refuses settings that are fine on a laptop but unsafe for real data.
func (c *Config) validateProduction() error {
	var problems []string
	if strings.Contains(c.EncryptionKeys, devEncryptionKey) {
		problems = append(problems, "ENCRYPTION_KEYS uses the public development key")
	}
	if !c.Auth.CookieSecure {
		problems = append(problems, "SESSION_COOKIE_SECURE must be true")
	}
	for _, o := range c.HTTP.AllowedOrigins {
		if !secureOrigin(o) {
			problems = append(problems, "CORS_ALLOWED_ORIGINS must be https:// origins (got "+o+")")
		}
	}
	if !secureOrigin(c.FrontendURL) {
		problems = append(problems, "FRONTEND_URL must be https://")
	}
	if len(problems) > 0 {
		return fmt.Errorf("unsafe production configuration: %s", strings.Join(problems, "; "))
	}
	return nil
}

func (c *Config) IsProduction() bool { return c.Env == "production" }

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

// getEnvRaw is getEnv where a variable that is set but empty means "empty", not the fallback.
func getEnvRaw(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
