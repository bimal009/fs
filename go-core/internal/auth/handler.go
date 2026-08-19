package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bimal009/distributed-file-system/responses"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc AuthService
	log *slog.Logger
}

func NewHandler(svc AuthService, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func (h *Handler) Register(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("register: bad request body", "error", err)
		c.JSON(http.StatusBadRequest, responses.Validation(err.Error()))
		return
	}

	user, err := h.svc.Register(c.Request.Context(), req)
	if err != nil {
		h.log.Error("register: failed", "email", req.Email, "error", err)
		c.JSON(http.StatusConflict, responses.Conflict(err.Error()))
		return
	}

	c.JSON(http.StatusCreated, responses.Created("registered", user))
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("login: bad request body", "error", err)
		c.JSON(http.StatusBadRequest, responses.Validation(err.Error()))
		return
	}

	userAgent := c.GetHeader("User-Agent")
	ipAddress := c.ClientIP()

	user, session, err := h.svc.Login(c.Request.Context(), req, userAgent, ipAddress)
	if err != nil {
		if errors.Is(err, UserNotFoundError) || errors.Is(err, InvalidCredentialsError) {
			c.JSON(http.StatusUnauthorized, responses.Unauthorized("invalid credentials"))
			return
		}
		h.log.Error("login: failed", "email", req.Email, "error", err)
		c.JSON(http.StatusInternalServerError, responses.InternalServerError("login failed"))
		return
	}

	c.SetCookie("session_id", session.ID.String(), int(time.Until(session.ExpiresAt).Seconds()), "/", "", true, true)

	c.JSON(http.StatusOK, responses.Success("logged in", user))
}

func (h *Handler) Me(c *gin.Context) {
	userID := c.GetString("userId")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized("unauthorized"))
		return
	}

	user, err := h.svc.Me(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, UserNotFoundError) {
			c.JSON(http.StatusNotFound, responses.NotFound("user not found"))
			return
		}
		h.log.Error("me: failed", "user_id", userID, "error", err)
		c.JSON(http.StatusInternalServerError, responses.InternalServerError("failed to fetch user"))
		return
	}

	c.JSON(http.StatusOK, responses.Success("ok", user))
}

func (h *Handler) Logout(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err != nil || sessionID == "" {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized("no active session"))
		return
	}

	if err := h.svc.Logout(c.Request.Context(), sessionID); err != nil {
		if errors.Is(err, SessionNotFoundError) {
			c.JSON(http.StatusNotFound, responses.NotFound("session not found"))
			return
		}
		h.log.Error("logout: failed", "session_id", sessionID, "error", err)
		c.JSON(http.StatusInternalServerError, responses.InternalServerError("logout failed"))
		return
	}

	c.SetCookie("session_id", "", -1, "/", "", true, true)
	c.JSON(http.StatusOK, responses.Success[any]("logged out", nil))
}
