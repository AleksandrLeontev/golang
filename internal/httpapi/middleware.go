package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"golang/internal/agent"
	"golang/internal/auth"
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
		if err != nil || claims.Principal != auth.PrincipalUser {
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

func (server *Server) agentJWTAuth() gin.HandlerFunc {
	return func(context *gin.Context) {
		bearerToken, found := strings.CutPrefix(context.GetHeader("Authorization"), "Bearer ")
		if !found || bearerToken == "" {
			context.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		claims, err := server.auth.ParseAccess(bearerToken)
		if err != nil || claims.Principal != auth.PrincipalAgent {
			context.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		context.Set("agentID", claims.AgentID)
		context.Next()
	}
}

func (server *Server) agentSessionAuth() gin.HandlerFunc {
	return func(context *gin.Context) {
		rawAgentID := sessions.Default(context).Get("agent_id")
		agentID, ok := rawAgentID.(int64)
		if !ok {
			context.Redirect(http.StatusSeeOther, "/agent/login")
			context.Abort()
			return
		}
		context.Set("agentID", agentID)
		context.Next()
	}
}

func (server *Server) adminSessionAuth() gin.HandlerFunc {
	return func(context *gin.Context) {
		currentAgent, err := server.agents.ByID(context.Request.Context(), currentAgentID(context))
		if err != nil {
			context.Redirect(http.StatusSeeOther, "/agent/login")
			context.Abort()
			return
		}
		if currentAgent.Role != agent.RoleAdmin {
			context.AbortWithStatus(http.StatusForbidden)
			return
		}
		context.Set("adminAgent", currentAgent)
		context.Next()
	}
}

func currentUserID(context *gin.Context) int64 {
	return context.GetInt64("userID")
}

func currentAgentID(context *gin.Context) int64 {
	return context.GetInt64("agentID")
}

func currentAdminAgent(context *gin.Context) *agent.Agent {
	currentAgent, _ := context.Get("adminAgent")
	adminAgent, _ := currentAgent.(*agent.Agent)
	return adminAgent
}
