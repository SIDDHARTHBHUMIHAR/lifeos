// Package response defines the standard JSON envelope for every API response.
//
// Success: {"data": ..., "meta": {...}}
// Error:   {"error": {"code": "...", "message": "...", "details": ...}, "request_id": "..."}
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// RequestIDKey is the gin context key holding the request's correlation ID.
const RequestIDKey = "request_id"

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

type errorEnvelope struct {
	Error     ErrorBody `json:"error"`
	RequestID string    `json:"request_id,omitempty"`
}

type Meta struct {
	Page       int   `json:"page,omitempty"`
	PageSize   int   `json:"page_size,omitempty"`
	TotalCount int64 `json:"total_count,omitempty"`
}

type dataEnvelope struct {
	Data any   `json:"data"`
	Meta *Meta `json:"meta,omitempty"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, dataEnvelope{Data: data})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, dataEnvelope{Data: data})
}

func List(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, dataEnvelope{Data: data, Meta: &meta})
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func Error(c *gin.Context, status int, code, message string, details any) {
	c.AbortWithStatusJSON(status, errorEnvelope{
		Error:     ErrorBody{Code: code, Message: message, Details: details},
		RequestID: c.GetString(RequestIDKey),
	})
}

func BadRequest(c *gin.Context, message string, details any) {
	Error(c, http.StatusBadRequest, "bad_request", message, details)
}

func Unauthorized(c *gin.Context) {
	Error(c, http.StatusUnauthorized, "unauthorized", "authentication required", nil)
}

func Forbidden(c *gin.Context) {
	Error(c, http.StatusForbidden, "forbidden", "you do not have access to this resource", nil)
}

func NotFound(c *gin.Context, message string) {
	Error(c, http.StatusNotFound, "not_found", message, nil)
}

func Internal(c *gin.Context) {
	Error(c, http.StatusInternalServerError, "internal_error", "something went wrong", nil)
}
