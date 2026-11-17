package httpapi

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (s *Server) homePage(c *gin.Context) {
	data := gin.H{"title": "Главная"}

	if uid, ok := sessions.Default(c).Get("user_id").(int64); ok {
		if u, err := s.users.ByID(c.Request.Context(), uid); err == nil {
			data["user"] = u
		}
	}

	c.HTML(http.StatusOK, "home.html", data)
}
