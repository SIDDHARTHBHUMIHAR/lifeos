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
	"github.com/siddharth/lifeos/backend/internal/modules/auth"
	"github.com/siddharth/lifeos/backend/internal/modules/health"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/users"
	"github.com/siddharth/lifeos/backend/internal/platform/encryption"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

type Deps struct {
	Config *config.Config
	Log    *slog.Logger
	DB     *gorm.DB
	Redis  *redis.Client

	Keyring   *encryption.Keyring
	Queue     integrations.Enqueuer
	Providers []integrations.Provider
}

func NewRouter(d Deps) *gin.Engine {
	if d.Config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.HandleMethodNotAllowed = true
	_ = r.SetTrustedProxies(nil) // set explicitly once a reverse proxy sits in front

	r.Use(
		middleware.RequestID(),
		middleware.Recovery(d.Log),
		middleware.Logger(d.Log),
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
	requireAuth := authHandler.RequireAuth()

	v1 := r.Group("/api/v1")
	health.NewHandler(d.DB, d.Redis).RegisterRoutes(v1)
	authHandler.RegisterRoutes(v1)
	users.NewHandler(users.NewService(usersRepo)).RegisterRoutes(v1, requireAuth)

	integrationsSvc := integrations.NewService(integrations.NewRepository(d.DB), integrations.NewRegistry(d.Providers...),
		d.Keyring, d.Queue, d.Redis, d.Log, d.Config.SyncInterval)
	integrations.NewHandler(integrationsSvc, limiter).RegisterRoutes(v1, requireAuth)

	return r
}
