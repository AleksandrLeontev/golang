package httpapi

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (server *Server) homePage(context *gin.Context) {
	data := gin.H{"title": "Главная"}

	if userID, ok := sessions.Default(context).Get("user_id").(int64); ok {
		if user, err := server.users.ByID(context.Request.Context(), userID); err == nil {
			data["user"] = user
		}
	}

	context.HTML(http.StatusOK, "home.html", data)
}
