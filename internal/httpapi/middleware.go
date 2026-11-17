package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// jwtAuth — для REST API: Bearer-токен в заголовке Authorization.
func (s *Server) jwtAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !found || tokenStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		claims, err := s.auth.ParseAccess(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		c.Set("userID", claims.UserID)
		c.Next()
	}
}

// sessionAuth — для HTML-страниц: user_id в сессионной cookie,
// незалогиненных отправляем на /login.
func (s *Server) sessionAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := sessions.Default(c).Get("user_id")
		id, ok := uid.(int64)
		if !ok {
			c.Redirect(http.StatusSeeOther, "/login")
			c.Abort()
			return
		}
		c.Set("userID", id)
		c.Next()
	}
}

func currentUserID(c *gin.Context) int64 {
	return c.GetInt64("userID")
}
