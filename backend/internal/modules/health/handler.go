// Package health exposes liveness and readiness probes.
package health

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/buildinfo"
)

type Handler struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewHandler(db *gorm.DB, redis *redis.Client) *Handler {
	return &Handler{db: db, redis: redis}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/health/live", h.Live)
	rg.GET("/health/ready", h.Ready)
}

// Live reports that the process is up. It does not touch dependencies.
func (h *Handler) Live(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok", "version": buildinfo.Version})
}

// Ready reports whether the API can serve traffic, i.e. Postgres and Redis are reachable.
func (h *Handler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	checks := gin.H{"postgres": "ok", "redis": "ok"}
	healthy := true

	if err := h.pingPostgres(ctx); err != nil {
		checks["postgres"] = "unavailable"
		healthy = false
	}
	if err := h.redis.Ping(ctx).Err(); err != nil {
		checks["redis"] = "unavailable"
		healthy = false
	}

	if !healthy {
		response.Error(c, http.StatusServiceUnavailable, "not_ready", "one or more dependencies are unavailable", checks)
		return
	}
	response.OK(c, gin.H{"status": "ok", "checks": checks})
}

func (h *Handler) pingPostgres(ctx context.Context) error {
	sqlDB, err := h.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}
