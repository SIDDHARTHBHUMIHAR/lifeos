// Package middleware holds cross-cutting HTTP middleware.
package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
)

const requestIDHeader = "X-Request-ID"

// RequestID reuses an incoming X-Request-ID (e.g. from the reverse proxy) or generates one.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(requestIDHeader)
		if id == "" || len(id) > 128 {
			id = uuid.NewString()
		}
		c.Set(response.RequestIDKey, id)
		c.Header(requestIDHeader, id)
		c.Next()
	}
}

// Logger writes one structured line per request. It never logs bodies, query strings or headers,
// so tokens and personal data stay out of the logs.
func Logger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		status := c.Writer.Status()
		attrs := []any{
			"request_id", c.GetString(response.RequestIDKey),
			"method", c.Request.Method,
			"route", route,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "error", c.Errors.String())
		}
		switch {
		case status >= http.StatusInternalServerError:
			log.Error("request", attrs...)
		case status >= http.StatusBadRequest:
			log.Warn("request", attrs...)
		default:
			log.Info("request", attrs...)
		}
	}
}

// Recovery converts panics into the standard 500 error envelope.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered", "request_id", c.GetString(response.RequestIDKey), "panic", r)
				_ = c.Error(fmt.Errorf("panic: %v", r)) // seen by error tracking
				response.Internal(c)
			}
		}()
		c.Next()
	}
}

// CORS allows the configured frontend origins to call the API with credentials (session cookies).
func CORS(allowed []string) gin.HandlerFunc {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		allowedSet[o] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if _, ok := allowedSet[origin]; ok {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID, X-CSRF-Token, If-Match")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Expose-Headers", "X-Request-ID")
			h.Add("Vary", "Origin")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// SameOrigin blocks cross-site requests that change state (CSRF defence in depth on top of
// SameSite=Lax cookies). Browsers always send Origin on cross-origin writes; clients that send
// neither Origin nor Sec-Fetch-Site are not browsers and cannot ride a victim's cookies.
func SameOrigin(allowed []string) gin.HandlerFunc {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		allowedSet[o] = struct{}{}
	}
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if origin := c.GetHeader("Origin"); origin != "" {
			if _, ok := allowedSet[origin]; !ok {
				response.Error(c, http.StatusForbidden, "cross_origin_rejected", "cross-origin request rejected", nil)
				return
			}
		} else if c.GetHeader("Sec-Fetch-Site") == "cross-site" {
			response.Error(c, http.StatusForbidden, "cross_origin_rejected", "cross-origin request rejected", nil)
			return
		}
		c.Next()
	}
}
