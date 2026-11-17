package httpapi

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"gin-demo/internal/auth"
	"gin-demo/internal/config"
	"gin-demo/internal/task"
	"gin-demo/internal/user"
)

// Server — аналог ApplicationController: держит зависимости и собирает роутер.
type Server struct {
	cfg    *config.Config
	users  *user.Store
	tasks  *task.Store
	auth   *auth.Service
	router *gin.Engine
}

func NewServer(cfg *config.Config, pool *pgxpool.Pool) *Server {
	s := &Server{
		cfg:   cfg,
		users: user.NewStore(pool),
		tasks: task.NewStore(pool),
		auth:  auth.NewService(cfg.JWTSecret, pool),
	}
	s.router = s.setupRouter()
	return s
}

func (s *Server) Run(addr string) error {
	return s.router.Run(addr)
}

func (s *Server) setupRouter() *gin.Engine {
	r := gin.Default()

	r.LoadHTMLGlob("web/templates/*")
	r.Static("/static", "web/static")

	// Сессии для браузерной части: данные сессии целиком в подписанной cookie.
	sessionStore := cookie.NewStore([]byte(s.cfg.SessionSecret))
	sessionStore.Options(sessions.Options{
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	r.Use(sessions.Sessions("gindemo", sessionStore))

	// --- HTML-страницы (сессии + cookies) ---
	r.GET("/", s.homePage)
	r.GET("/register", s.registerPage)
	r.POST("/register", s.registerSubmit)
	r.GET("/login", s.loginPage)
	r.POST("/login", s.loginSubmit)
	r.POST("/logout", s.logoutSubmit)

	pages := r.Group("/tasks", s.sessionAuth())
	{
		pages.GET("", s.tasksPage)
		pages.POST("", s.taskCreateForm)
		pages.POST("/:id/toggle", s.taskToggleForm)
		pages.POST("/:id/delete", s.taskDeleteForm)
	}

	// --- REST API (JWT) ---
	authAPI := r.Group("/auth")
	{
		authAPI.POST("/register", s.apiRegister)
		authAPI.POST("/login", s.apiLogin)
		authAPI.POST("/refresh", s.apiRefresh)
		authAPI.POST("/logout", s.apiLogout)
	}

	api := r.Group("/api", s.jwtAuth())
	{
		api.GET("/me", s.apiMe)
		api.GET("/tasks", s.apiListTasks)
		api.GET("/tasks/:id", s.apiGetTask)
		api.POST("/tasks", s.apiCreateTask)
		api.PUT("/tasks/:id", s.apiUpdateTask)
		api.DELETE("/tasks/:id", s.apiDeleteTask)
	}

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	return r
}
