package auth

import (
	"net/http"

	"github.com/bimal009/distributed-file-system/responses"
	"github.com/gin-gonic/gin"
)

func AuthMiddleware(authService AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID, err := c.Cookie("session_id")
		if err != nil {
			c.JSON(http.StatusUnauthorized, responses.Unauthorized("Invalid session"))
			c.Abort()
			return
		}

		session, err := authService.ValidateSession(c.Request.Context(), sessionID)
		if err != nil {
			c.JSON(http.StatusUnauthorized, responses.Unauthorized("Session expired or invalid"))
			c.Abort()
			return
		}

		c.Set("userId", session.UserID.String())
		c.Next()
	}
}
