// Package authctx carries the authenticated identity through the gin context.
// It sits outside the auth module so any module can read the current user without importing auth.
package authctx

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	userIDKey    = "auth.user_id"
	sessionIDKey = "auth.session_id"
)

func Set(c *gin.Context, userID, sessionID uuid.UUID) {
	c.Set(userIDKey, userID)
	c.Set(sessionIDKey, sessionID)
}

// UserID returns the authenticated user. Only call it behind the auth middleware.
func UserID(c *gin.Context) uuid.UUID {
	id, _ := c.Get(userIDKey)
	uid, _ := id.(uuid.UUID)
	return uid
}

func SessionID(c *gin.Context) uuid.UUID {
	id, _ := c.Get(sessionIDKey)
	sid, _ := id.(uuid.UUID)
	return sid
}
