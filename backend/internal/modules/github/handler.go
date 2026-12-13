package github

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/auth"
)

const (
	stateCookie     = "lifeos_github_state"
	callbackPath    = "/api/v1/auth/github/callback"
	settingsPath    = "/settings/integrations"
	loginPath       = "/login"
	postLoginTarget = "/dashboard"
)

type Handler struct {
	svc  *Service
	auth *auth.Handler
	cfg  *config.Config
	log  *slog.Logger
}

func NewHandler(svc *Service, authHandler *auth.Handler, cfg *config.Config, log *slog.Logger) *Handler {
	return &Handler{svc: svc, auth: authHandler, cfg: cfg, log: log}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	rg.GET("/auth/github/login", h.StartLogin)
	rg.GET("/auth/github/callback", h.Callback)
	rg.GET("/integrations/github/connect", requireAuth, h.StartConnect)

	g := rg.Group("/github", requireAuth)
	g.GET("/install-url", h.GetInstallURL)
	g.GET("/overview", h.GetOverview)
	g.GET("/repositories", h.GetRepositories)
	g.GET("/health", h.GetHealth)
	g.GET("/repositories/:id/report", h.GetReport)
	g.GET("/activity", h.GetActivity)
	g.GET("/workflow-runs", h.GetWorkflowRuns)
	g.GET("/contributions", h.GetContributions)
}

// RegisterDisabledRoutes answers the sign-in and connect routes when the GitHub App is not configured.
func RegisterDisabledRoutes(rg *gin.RouterGroup, cfg *config.Config) {
	disabled := func(c *gin.Context) {
		response.Error(c, http.StatusServiceUnavailable, "github_not_configured", "GitHub is not configured on this server", nil)
	}
	rg.GET("/auth/github/login", disabled)
	rg.GET("/integrations/github/connect", disabled)
}

func (h *Handler) StartLogin(c *gin.Context) {
	h.start(c, modeLogin, uuid.Nil)
}

func (h *Handler) StartConnect(c *gin.Context) {
	h.start(c, modeConnect, authctx.UserID(c))
}

func (h *Handler) start(c *gin.Context, mode string, userID uuid.UUID) {
	authorizeURL, state, err := h.svc.Begin(c.Request.Context(), mode, userID)
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	// #nosec G124 -- Secure comes from SESSION_COOKIE_SECURE, which production refuses to run without
	// (config.validateProduction); only local development runs over plain http.
	http.SetCookie(c.Writer, &http.Cookie{
		Name: stateCookie, Value: state, Path: callbackPath, MaxAge: int(stateTTL.Seconds()),
		HttpOnly: true, Secure: h.cfg.Auth.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	c.Redirect(http.StatusFound, authorizeURL)
}

func (h *Handler) Callback(c *gin.Context) {
	cookieState, _ := c.Cookie(stateCookie)
	// #nosec G124 -- Secure comes from SESSION_COOKIE_SECURE, which production refuses to run without
	// (config.validateProduction); only local development runs over plain http.
	http.SetCookie(c.Writer, &http.Cookie{Name: stateCookie, Path: callbackPath, MaxAge: -1, HttpOnly: true, Secure: h.cfg.Auth.CookieSecure, SameSite: http.SameSiteLaxMode})

	state := c.Query("state")
	if c.Query("error") != "" {
		h.redirectError(c, "", errAccessDenied)
		return
	}
	if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(cookieState)) != 1 {
		h.redirectError(c, "", errStateInvalid)
		return
	}

	var current *uuid.UUID
	if id, ok := h.auth.CurrentUser(c); ok {
		current = &id
	}
	res, err := h.svc.Complete(c.Request.Context(), state, c.Query("code"), current,
		auth.ClientInfo{UserAgent: c.Request.UserAgent(), IP: c.ClientIP()})
	mode := ""
	if res != nil {
		mode = res.Mode
	}
	if err != nil {
		h.redirectError(c, mode, err)
		return
	}

	if res.Mode == modeLogin {
		h.auth.SetSessionCookie(c, res.SessionToken)
		c.Redirect(http.StatusFound, h.cfg.FrontendURL+postLoginTarget)
		return
	}
	c.Redirect(http.StatusFound, h.cfg.FrontendURL+settingsPath+"?connected=github")
}

func (h *Handler) redirectError(c *gin.Context, mode string, err error) {
	code := "unexpected"
	var fe *FlowError
	if errors.As(err, &fe) {
		code = fe.Code
	} else {
		h.log.Error("github oauth callback failed", "request_id", c.GetString(response.RequestIDKey), "error", err)
	}
	target := loginPath
	if mode == modeConnect {
		target = settingsPath
	}
	c.Redirect(http.StatusFound, h.cfg.FrontendURL+target+"?github_error="+url.QueryEscape(code))
}

func (h *Handler) GetInstallURL(c *gin.Context) {
	response.OK(c, gin.H{"install_url": h.svc.InstallURL()})
}

func (h *Handler) GetOverview(c *gin.Context) {
	o, err := h.svc.Overview(c.Request.Context(), authctx.UserID(c))
	h.reply(c, o, err)
}

func (h *Handler) GetRepositories(c *gin.Context) {
	repos, err := h.svc.Repositories(c.Request.Context(), authctx.UserID(c))
	h.reply(c, repos, err)
}

func (h *Handler) GetHealth(c *gin.Context) {
	list, err := h.svc.Health(c.Request.Context(), authctx.UserID(c))
	h.reply(c, list, err)
}

// GetReport is a project activity report: weekly activity (?weeks=4..52, default 12), releases
// and health of one repository.
func (h *Handler) GetReport(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "repository not found")
		return
	}
	rep, err := h.svc.Report(c.Request.Context(), authctx.UserID(c), id, intQuery(c, "weeks", 12, 4, 52))
	if errors.Is(err, ErrNotFound) {
		response.NotFound(c, "repository not found")
		return
	}
	h.reply(c, rep, err)
}

func (h *Handler) GetActivity(c *gin.Context) {
	items, err := h.svc.Activity(c.Request.Context(), authctx.UserID(c), intQuery(c, "limit", 30, 1, 100))
	h.reply(c, items, err)
}

func (h *Handler) GetWorkflowRuns(c *gin.Context) {
	runs, err := h.svc.WorkflowRuns(c.Request.Context(), authctx.UserID(c), c.Query("failed") == "true", intQuery(c, "limit", 20, 1, 100))
	h.reply(c, runs, err)
}

func (h *Handler) GetContributions(c *gin.Context) {
	days, err := h.svc.Contributions(c.Request.Context(), authctx.UserID(c), intQuery(c, "days", 365, 1, 366))
	h.reply(c, days, err)
}

func (h *Handler) reply(c *gin.Context, data any, err error) {
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, data)
}

func intQuery(c *gin.Context, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}
