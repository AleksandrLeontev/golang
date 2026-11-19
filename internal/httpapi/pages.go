package httpapi

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"golang/internal/agent"
)

func (server *Server) homePage(context *gin.Context) {
	data := gin.H{"title": "Главная"}

	if userID, ok := sessions.Default(context).Get("user_id").(int64); ok {
		if user, err := server.users.ByID(context.Request.Context(), userID); err == nil {
			data["user"] = user
		}
	}
	if agentID, ok := sessions.Default(context).Get("agent_id").(int64); ok {
		if currentAgent, err := server.agents.ByID(context.Request.Context(), agentID); err == nil {
			data["agent"] = currentAgent
			data["isAdmin"] = currentAgent.Role == agent.RoleAdmin
		}
	}

	context.HTML(http.StatusOK, "home.html", data)
}
