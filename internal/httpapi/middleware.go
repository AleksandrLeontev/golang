package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// jwtAuth — для REST API: Bearer-токен в заголовке Authorization.
func (server *Server) jwtAuth() gin.HandlerFunc {
	return func(context *gin.Context) {
		bearerToken, found := strings.CutPrefix(context.GetHeader("Authorization"), "Bearer ")
		if !found || bearerToken == "" {
			context.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		claims, err := server.auth.ParseAccess(bearerToken)
		if err != nil {
			context.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		context.Set("userID", claims.UserID)
		context.Next()
	}
}

// sessionAuth — для HTML-страниц: user_id в сессионной cookie,
// незалогиненных отправляем на /login.
func (server *Server) sessionAuth() gin.HandlerFunc {
	return func(context *gin.Context) {
		rawUserID := sessions.Default(context).Get("user_id")
		userID, ok := rawUserID.(int64)
		if !ok {
			context.Redirect(http.StatusSeeOther, "/login")
			context.Abort()
			return
		}
		context.Set("userID", userID)
		context.Next()
	}
}

func currentUserID(context *gin.Context) int64 {
	return context.GetInt64("userID")
}
