// Package ratelimit implements fixed-window rate limiting backed by Redis.
package ratelimit

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
)

type Limiter struct {
	rdb *redis.Client
	log *slog.Logger
}

func New(rdb *redis.Client, log *slog.Logger) *Limiter {
	return &Limiter{rdb: rdb, log: log}
}

// incrScript increments the counter and starts the window on the first hit, atomically.
var incrScript = redis.NewScript(`
local n = redis.call("INCR", KEYS[1])
if n == 1 then redis.call("PEXPIRE", KEYS[1], ARGV[1]) end
return {n, redis.call("PTTL", KEYS[1])}
`)

// Allow records one hit for key and reports whether it is within limit per window.
// If Redis is unavailable it fails open, so an outage does not lock everyone out.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration) {
	res, err := incrScript.Run(ctx, l.rdb, []string{"ratelimit:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		l.log.Warn("rate limiter unavailable, allowing request", "error", err)
		return true, 0
	}
	return res[0] <= int64(limit), time.Duration(res[1]) * time.Millisecond
}

// ByIP limits requests per client IP for the named route group.
func (l *Limiter) ByIP(name string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retry := l.Allow(c.Request.Context(), name+":ip:"+c.ClientIP(), limit, window); !ok {
			TooManyRequests(c, retry)
			return
		}
		c.Next()
	}
}

func TooManyRequests(c *gin.Context, retryAfter time.Duration) {
	secs := int(retryAfter.Seconds())
	if secs < 1 {
		secs = 1
	}
	c.Header("Retry-After", strconv.Itoa(secs))
	response.Error(c, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later", nil)
}
