package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	sloggin "github.com/samber/slog-gin"

	"golang/internal/auth"
	"golang/internal/config"
	"golang/internal/task"
	"golang/internal/user"
)

// Server — аналог ApplicationController: держит зависимости и собирает роутер.
type Server struct {
	config *config.Config
	users  *user.Store
	tasks  *task.Store
	auth   *auth.Service
	logger *slog.Logger
	router *gin.Engine
}

func NewServer(config *config.Config, pool *pgxpool.Pool, logger *slog.Logger) *Server {
	// Gin читает GIN_MODE при инициализации пакета — ещё до main() и до
	// загрузки .env, поэтому выставляем режим явно из конфига.
	gin.SetMode(config.GinMode)

	server := &Server{
		config: config,
		users:  user.NewStore(pool),
		tasks:  task.NewStore(pool),
		auth:   auth.NewService(config.JWTSecret, pool),
		logger: logger,
	}
	server.router = server.setupRouter()
	return server
}

func (server *Server) Run(address string) error {
	return server.router.Run(address)
}

func (server *Server) setupRouter() *gin.Engine {
	// gin.New(), а не gin.Default(): стандартные Logger/Recovery пишут
	// неструктурированный текст — заменяем их middleware на slog.
	router := gin.New()

	// Лог каждого запроса: метод, путь, статус, длительность, IP, request id.
	// /health вызывается балансировщиком постоянно — не засоряем им логи.
	loggerConfig := sloggin.DefaultConfig()
	loggerConfig.Filters = []sloggin.Filter{sloggin.IgnorePath("/health")}
	// Отладочный вывод gin (список роутов, warning'и) тоже уводим в slog.
	loggerConfig.HandleGinDebug = true
	router.Use(sloggin.NewWithConfig(server.logger, loggerConfig))

	router.Use(gin.CustomRecovery(func(context *gin.Context, recovered any) {
		server.logger.Error("panic recovered",
			"error", recovered,
			"path", context.Request.URL.Path,
			"stack", string(debug.Stack()),
		)
		context.AbortWithStatus(http.StatusInternalServerError)
	}))

	router.LoadHTMLGlob("web/templates/*")
	router.Static("/static", "web/static")

	// Сессии для браузерной части: данные сессии целиком в подписанной cookie.
	sessionStore := cookie.NewStore([]byte(server.config.SessionSecret))
	sessionStore.Options(sessions.Options{
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	router.Use(sessions.Sessions("golang", sessionStore))

	// --- HTML-страницы (сессии + cookies) ---
	router.GET("/", server.homePage)
	router.GET("/register", server.registerPage)
	router.POST("/register", server.registerSubmit)
	router.GET("/login", server.loginPage)
	router.POST("/login", server.loginSubmit)
	router.POST("/logout", server.logoutSubmit)

	pages := router.Group("/tasks", server.sessionAuth())
	{
		pages.GET("", server.tasksPage)
		pages.POST("", server.taskCreateForm)
		pages.POST("/:id/toggle", server.taskToggleForm)
		pages.POST("/:id/delete", server.taskDeleteForm)
	}

	// --- REST API (JWT) ---
	authAPI := router.Group("/auth")
	{
		authAPI.POST("/register", server.apiRegister)
		authAPI.POST("/login", server.apiLogin)
		authAPI.POST("/refresh", server.apiRefresh)
		authAPI.POST("/logout", server.apiLogout)
	}

	api := router.Group("/api", server.jwtAuth())
	{
		api.GET("/me", server.apiMe)
		api.GET("/tasks", server.apiListTasks)
		api.GET("/tasks/:id", server.apiGetTask)
		api.POST("/tasks", server.apiCreateTask)
		api.PUT("/tasks/:id", server.apiUpdateTask)
		api.DELETE("/tasks/:id", server.apiDeleteTask)
	}

	router.GET("/health", func(context *gin.Context) {
		context.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	return router
}
