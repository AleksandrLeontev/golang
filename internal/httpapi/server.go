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

	"golang/internal/agent"
	"golang/internal/auth"
	"golang/internal/config"
	"golang/internal/queue"
	"golang/internal/task"
	"golang/internal/user"
)

// Server — аналог ApplicationController: держит зависимости и собирает роутер.
type Server struct {
	config       *config.Config
	users        *user.Store
	agents       *agent.Store
	queues       *queue.Store
	tasks        *task.Store
	userService  *user.Service
	agentService *agent.Service
	taskService  *task.Service
	auth         *auth.Service
	logger       *slog.Logger
	router       *gin.Engine
}

func NewServer(config *config.Config, pool *pgxpool.Pool, logger *slog.Logger, publisher task.CreatedPublisher) *Server {
	// Gin читает GIN_MODE при инициализации пакета — ещё до main() и до
	// загрузки .env, поэтому выставляем режим явно из конфига.
	gin.SetMode(config.GinMode)

	userStore := user.NewStore(pool)
	agentStore := agent.NewStore(pool)
	taskStore := task.NewStore(pool)
	server := &Server{
		config:       config,
		users:        userStore,
		agents:       agentStore,
		queues:       queue.NewStore(pool),
		tasks:        taskStore,
		userService:  user.NewService(userStore),
		agentService: agent.NewService(agentStore),
		taskService:  task.NewService(taskStore, task.NewFileImageStore(config.UploadDirectory), publisher),
		auth:         auth.NewService(config.JWTSecret, pool),
		logger:       logger,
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
	router.Static("/uploads", server.config.UploadDirectory)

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
	router.GET("/agent/login", server.agentLoginPage)
	router.POST("/agent/login", server.agentLoginSubmit)
	router.POST("/agent/logout", server.agentLogoutSubmit)

	pages := router.Group("/tasks", server.sessionAuth())
	{
		pages.GET("", server.tasksPage)
		pages.POST("", server.taskCreateForm)
		pages.POST("/:id/delete", server.taskDeleteForm)
	}

	agentPages := router.Group("/agent/tasks", server.agentSessionAuth())
	{
		agentPages.GET("", server.agentTasksPage)
		agentPages.POST("/get", server.agentGetTaskForm)
		agentPages.POST("/:id/complete", server.agentCompleteTaskForm)
	}

	adminPages := router.Group("/agent/admin", server.agentSessionAuth(), server.adminSessionAuth())
	{
		adminPages.GET("", server.adminHomePage)
		adminPages.GET("/queues", server.adminQueuesPage)
		adminPages.GET("/queues/new", server.adminQueueNewPage)
		adminPages.POST("/queues", server.adminQueueCreate)
		adminPages.GET("/queues/:id/edit", server.adminQueueEditPage)
		adminPages.POST("/queues/:id", server.adminQueueUpdate)
		adminPages.POST("/queues/:id/delete", server.adminQueueDelete)
		adminPages.GET("/tags", server.adminTagsPage)
		adminPages.GET("/tags/new", server.adminTagNewPage)
		adminPages.POST("/tags", server.adminTagCreate)
		adminPages.GET("/tags/:id/edit", server.adminTagEditPage)
		adminPages.POST("/tags/:id", server.adminTagUpdate)
		adminPages.POST("/tags/:id/delete", server.adminTagDelete)
		adminPages.GET("/agents", server.adminAgentsPage)
		adminPages.POST("/agents", server.adminAgentCreate)
		adminPages.POST("/agents/:id/role", server.adminAgentChangeRole)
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

	agentAuthAPI := router.Group("/agent/auth")
	{
		agentAuthAPI.POST("/login", server.apiAgentLogin)
		agentAuthAPI.POST("/refresh", server.apiAgentRefresh)
		agentAuthAPI.POST("/logout", server.apiAgentLogout)
	}

	agentAPI := router.Group("/agent/api", server.agentJWTAuth())
	{
		agentAPI.GET("/me", server.apiAgentMe)
		agentAPI.GET("/tasks", server.apiAgentListTasks)
		agentAPI.POST("/tasks/get", server.apiAgentGetTask)
		agentAPI.POST("/tasks/:id/complete", server.apiAgentCompleteTask)
	}

	router.GET("/health", func(context *gin.Context) {
		context.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	return router
}
