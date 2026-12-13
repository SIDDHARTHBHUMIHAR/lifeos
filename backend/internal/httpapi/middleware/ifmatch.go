package middleware

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
)

// VersionedRoutes maps update/delete routes to the table whose updated_at is the version.
var VersionedRoutes = map[string]string{
	"/api/v1/tasks/:id":                 "tasks",
	"/api/v1/projects/:id":              "projects",
	"/api/v1/knowledge/notes/:id":       "notes",
	"/api/v1/knowledge/bookmarks/:id":   "bookmarks",
	"/api/v1/knowledge/resources/:id":   "learning_resources",
	"/api/v1/events/:id":                "events",
	"/api/v1/finance/transactions/:id":  "transactions",
	"/api/v1/finance/subscriptions/:id": "subscriptions",
	"/api/v1/goals/:id":                 "goals",
	"/api/v1/habits/:id":                "habits",
}

// IfMatch runs right after authentication (see the router), so the user is known. It
// implements optimistic concurrency (SOP §7.3): a PATCH/DELETE may send
// If-Match: "<updated_at of the version it was based on>". If the row changed since, the
// request is refused with 412 and the current row, so the client can resolve the conflict
// instead of silently overwriting someone else's edit (another device, or an offline edit
// replayed later). Requests without If-Match behave as before.
func IfMatch(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := c.Request.Method
		table, ok := VersionedRoutes[c.FullPath()]
		header := strings.Trim(strings.TrimPrefix(c.GetHeader("If-Match"), "W/"), `"`)
		if !ok || header == "" || (m != http.MethodPatch && m != http.MethodDelete) {
			return // nothing to check; the chain continues
		}
		base, err := time.Parse(time.RFC3339Nano, header)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "bad_request", "If-Match must be the updated_at value of the record", nil)
			return
		}
		var row struct {
			UpdatedAt time.Time
			Current   string
		}
		// table comes from the fixed map above, never from the request.
		res := db.WithContext(c.Request.Context()).Raw(
			`SELECT t.updated_at, to_jsonb(t)::text AS current FROM `+table+` t WHERE t.id = ? AND t.user_id = ?`,
			c.Param("id"), authctx.UserID(c)).Scan(&row)
		if res.Error != nil || res.RowsAffected == 0 {
			return // let the handler answer (404 etc.)
		}
		if row.UpdatedAt.After(base) {
			var current map[string]any
			_ = json.Unmarshal([]byte(row.Current), &current)
			delete(current, "search") // generated full-text column
			response.Error(c, http.StatusPreconditionFailed, "conflict",
				"this was changed elsewhere since you loaded it", map[string]any{"current": current})
			return
		}
	}
}
