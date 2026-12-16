// Package httpapi wires middleware and module routes into the Gin engine.
package httpapi

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/httpapi/middleware"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/account"
	"github.com/siddharth/lifeos/backend/internal/modules/analytics"
	"github.com/siddharth/lifeos/backend/internal/modules/assistant"
	"github.com/siddharth/lifeos/backend/internal/modules/auth"
	"github.com/siddharth/lifeos/backend/internal/modules/calendar"
	"github.com/siddharth/lifeos/backend/internal/modules/drops"
	"github.com/siddharth/lifeos/backend/internal/modules/finance"
	"github.com/siddharth/lifeos/backend/internal/modules/fitness"
	"github.com/siddharth/lifeos/backend/internal/modules/games"
	"github.com/siddharth/lifeos/backend/internal/modules/github"
	"github.com/siddharth/lifeos/backend/internal/modules/goals"
	"github.com/siddharth/lifeos/backend/internal/modules/habits"
	"github.com/siddharth/lifeos/backend/internal/modules/health"
	"github.com/siddharth/lifeos/backend/internal/modules/insights"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/knowledge"
	"github.com/siddharth/lifeos/backend/internal/modules/leetcode"
	"github.com/siddharth/lifeos/backend/internal/modules/notifications"
	"github.com/siddharth/lifeos/backend/internal/modules/progress"
	"github.com/siddharth/lifeos/backend/internal/modules/semantic"
	"github.com/siddharth/lifeos/backend/internal/modules/system"
	"github.com/siddharth/lifeos/backend/internal/modules/tasks"
	"github.com/siddharth/lifeos/backend/internal/modules/tokens"
	"github.com/siddharth/lifeos/backend/internal/modules/users"
	"github.com/siddharth/lifeos/backend/internal/platform/embed"
	"github.com/siddharth/lifeos/backend/internal/platform/encryption"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
	"github.com/siddharth/lifeos/backend/internal/platform/mailer"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

type Deps struct {
	Config *config.Config
	Log    *slog.Logger
	DB     *gorm.DB
	Redis  *redis.Client

	Keyring   *encryption.Keyring
	Queue     integrations.Enqueuer
	Providers []integrations.Provider
	// LLM is optional; built from Config.AI when nil (tests inject a client for a fake server).
	LLM *llm.Client
	// Embed is optional; built from Config.Embed when nil (tests inject one for a fake server).
	Embed *embed.Client
	// Storage is optional; a local store at Config.Storage.Dir is used when nil.
	Storage storage.Store
	// Notifications is optional; one is built from Config.SMTP when nil.
	Notifications *notifications.Service
}

func NewRouter(d Deps) *gin.Engine {
	if d.Config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.HandleMethodNotAllowed = true
	// Only the configured reverse proxies may set the client IP (X-Forwarded-For); otherwise
	// anyone could spoof it to dodge rate limits.
	if len(d.Config.HTTP.TrustedProxies) > 0 {
		if err := r.SetTrustedProxies(d.Config.HTTP.TrustedProxies); err != nil {
			d.Log.Error("invalid TRUSTED_PROXIES; trusting none", "error", err)
			_ = r.SetTrustedProxies(nil)
		}
	} else {
		_ = r.SetTrustedProxies(nil)
	}

	// Error tracking wraps Recovery so it sees the 500 a panic turns into.
	systemSvc := system.NewService(d.DB, d.Config.OwnerEmails, nil, d.Log)
	r.Use(
		middleware.RequestID(),
		systemSvc.Middleware(),
		middleware.Recovery(d.Log),
		middleware.Logger(d.Log),
		metrics.HTTP(),
		middleware.CORS(d.Config.HTTP.AllowedOrigins),
		middleware.SameOrigin(d.Config.HTTP.AllowedOrigins),
	)

	r.NoRoute(func(c *gin.Context) { response.NotFound(c, "route not found") })
	r.NoMethod(func(c *gin.Context) {
		response.Error(c, 405, "method_not_allowed", "method not allowed", nil)
	})

	limiter := ratelimit.New(d.Redis, d.Log)
	usersRepo := users.NewRepository(d.DB)
	authSvc := auth.NewService(auth.NewRepository(d.DB), usersRepo, d.Redis, d.Log, d.Config.Auth.SessionTTL)
	authHandler := auth.NewHandler(authSvc, d.Config.Auth, limiter)
	// Every protected route: authenticate, then (for versioned updates sending If-Match) check
	// the record hasn't changed since the client loaded it.
	authOnly, ifMatch := authHandler.RequireAuth(), middleware.IfMatch(d.DB)
	requireAuth := func(c *gin.Context) {
		authOnly(c)
		if !c.IsAborted() {
			ifMatch(c)
		}
	}

	v1 := r.Group("/api/v1")
	health.NewHandler(d.DB, d.Redis).RegisterRoutes(v1)
	authHandler.RegisterRoutes(v1)
	users.NewHandler(users.NewService(usersRepo)).RegisterRoutes(v1, requireAuth)

	integrationsSvc := integrations.NewService(integrations.NewRepository(d.DB), integrations.NewRegistry(d.Providers...),
		d.Keyring, d.Queue, d.Redis, d.Log, d.Config.SyncInterval)
	integrations.NewHandler(integrationsSvc, limiter).RegisterRoutes(v1, requireAuth)

	notificationsSvc := d.Notifications
	if notificationsSvc == nil {
		notificationsSvc = notifications.NewService(d.DB, d.Queue, mailer.New(mailer.Config(d.Config.SMTP)), d.Config.FrontendURL, d.Log)
		if p := d.Config.Push; p.Enabled() {
			notificationsSvc.SetPush(notifications.PushOptions{PublicKey: p.PublicKey, PrivateKey: p.PrivateKey, Subject: p.Subject})
		}
	}
	integrationsSvc.SetNotifier(notificationsSvc)
	notifications.NewHandler(notificationsSvc, limiter).RegisterRoutes(v1, requireAuth)
	system.NewHandler(systemSvc, limiter).RegisterRoutes(v1, requireAuth)
	financeSvc := finance.NewService(d.DB, notificationsSvc)
	finance.NewHandler(financeSvc).RegisterRoutes(v1, requireAuth)
	knowledgeSvc := knowledge.NewService(d.DB)
	store := d.Storage
	if store == nil {
		if local, err := storage.NewLocal(d.Config.Storage.Dir); err == nil {
			store = local
		} else {
			d.Log.Error("document storage unavailable; uploads disabled", "error", err)
		}
	}
	account.NewHandler(account.NewService(d.DB, authSvc, integrationsSvc, store, d.Log), d.Config.Auth, limiter).RegisterRoutes(v1, requireAuth)
	if store != nil {
		knowledgeSvc.WithStorage(store, knowledge.DocumentLimits{
			MaxBytes:   int64(d.Config.Storage.MaxFileMB) << 20,
			QuotaBytes: int64(d.Config.Storage.UserQuotaMB) << 20,
		})
	}
	knowledge.NewHandler(knowledgeSvc).RegisterRoutes(v1, requireAuth)
	tokensSvc := tokens.NewService(d.DB)
	if store != nil {
		dropsSvc := drops.NewService(d.DB, store, notificationsSvc, drops.LimitsFrom(d.Config.Storage), d.Log)
		drops.NewHandler(dropsSvc).RegisterRoutes(v1, requireAuth, tokensSvc.SessionOrToken(requireAuth, tokens.ScopeDropWrite))
	}
	tokens.NewHandler(tokensSvc).RegisterRoutes(v1, requireAuth)
	fitness.NewHandler(fitness.NewService(d.DB), limiter).RegisterRoutes(v1, requireAuth, tokensSvc.Require(tokens.ScopeHealthWrite))
	games.NewHandler(games.NewService(d.DB)).RegisterRoutes(v1, requireAuth)
	progress.NewHandler(progress.NewService(d.DB)).RegisterRoutes(v1, requireAuth)

	leetcodeSvc := leetcode.NewService(leetcode.NewClient(d.Config.LeetCode.GraphQLURL), leetcode.NewStore(d.DB), integrationsSvc)
	leetcode.NewHandler(leetcodeSvc).RegisterRoutes(v1, requireAuth)

	analyticsSvc := analytics.NewService(d.DB)
	analytics.NewHandler(analyticsSvc).RegisterRoutes(v1, requireAuth)
	tasksSvc := tasks.NewService(tasks.NewStore(d.DB))
	tasks.NewHandler(tasksSvc).RegisterRoutes(v1, requireAuth)
	calendarSvc := calendar.NewService(d.DB, tasksSvc)
	calendar.NewHandler(calendarSvc).RegisterRoutes(v1, requireAuth)
	goalsSvc := goals.NewService(d.DB)
	goals.NewHandler(goalsSvc).RegisterRoutes(v1, requireAuth)
	insights.NewHandler(insights.NewService(d.DB, goalsSvc)).RegisterRoutes(v1, requireAuth)
	habitsSvc := habits.NewService(d.DB)
	habits.NewHandler(habitsSvc).RegisterRoutes(v1, requireAuth)

	// Which sign-in methods the login page should offer.
	v1.GET("/auth/providers", func(c *gin.Context) {
		response.OK(c, gin.H{"github": d.Config.GitHub.Enabled()})
	})
	if d.Config.GitHub.Enabled() {
		githubSvc := github.NewService(github.NewClient(d.Config.GitHub), github.NewStore(d.DB), d.Redis, authSvc, usersRepo, integrationsSvc)
		github.NewHandler(githubSvc, authHandler, d.Config, d.Log).RegisterRoutes(v1, requireAuth)
	} else {
		github.RegisterDisabledRoutes(v1, d.Config)
	}

	// The assistant goes last: its tools call into every other module.
	aiTools := assistant.BuildTools(assistant.Services{
		DB: d.DB, Tasks: tasksSvc, Calendar: calendarSvc, Goals: goalsSvc, Habits: habitsSvc, Analytics: analyticsSvc,
		GitHub: github.NewStore(d.DB), LeetCode: leetcodeSvc, Finance: financeSvc, Knowledge: knowledgeSvc,
	})
	aiClient := d.LLM
	if aiClient == nil && d.Config.AI.Enabled() {
		aiClient = llm.New(llm.Config{BaseURL: d.Config.AI.BaseURL, APIKey: d.Config.AI.APIKey, Model: d.Config.AI.Model, Temperature: 0.2, ReasoningEffort: d.Config.AI.ReasoningEffort})
	}
	embedClient := d.Embed
	if embedClient == nil {
		embedClient = embed.New(d.Config.Embed.URL, d.Config.Embed.Model)
	}
	semanticSvc := semantic.NewService(d.DB, embedClient, store, d.Log)
	knowledgeSvc.WithSemantic(semanticSvc)
	semantic.NewHandler(semanticSvc, aiClient, limiter).RegisterRoutes(v1, requireAuth)
	assistant.NewHandler(
		assistant.NewService(d.DB, aiClient, aiTools, limiter, assistant.Limits{PerMinute: d.Config.AI.MessagesPerMin, PerDay: d.Config.AI.MessagesPerDay}, d.Log),
		assistant.NewReporter(d.DB, aiClient, knowledgeSvc, notificationsSvc, d.Log),
	).RegisterRoutes(v1, requireAuth)

	return r
}
