package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"golang/internal/agent"
	"golang/internal/auth"
	"golang/internal/task"
)

func (server *Server) apiAgentLogin(context *gin.Context) {
	var input credentials
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	authenticatedAgent, err := server.authenticateAgent(context, input.Email, input.Password)
	if err != nil {
		context.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}
	server.respondWithAgentTokens(context, authenticatedAgent.ID)
}

func (server *Server) apiAgentRefresh(context *gin.Context) {
	var input struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	agentID, newRefreshToken, err := server.auth.RotateAgent(context.Request.Context(), input.RefreshToken)
	if err != nil {
		context.JSON(http.StatusUnauthorized, gin.H{"error": "invalid refresh token"})
		return
	}
	accessToken, err := server.auth.IssueAgentAccess(agentID)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": newRefreshToken,
		"expires_in":    server.auth.AccessTTLSeconds(),
		"token_type":    "Bearer",
	})
}

func (server *Server) apiAgentLogout(context *gin.Context) {
	var input struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_ = server.auth.RevokeAgent(context.Request.Context(), input.RefreshToken)
	context.Status(http.StatusNoContent)
}

func (server *Server) apiAgentMe(context *gin.Context) {
	currentAgent, err := server.agents.ByID(context.Request.Context(), currentAgentID(context))
	if err != nil {
		context.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
		return
	}
	context.JSON(http.StatusOK, currentAgent)
}

func (server *Server) apiAgentListTasks(context *gin.Context) {
	tasks, err := server.tasks.ListAll(context.Request.Context())
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list tasks"})
		return
	}
	context.JSON(http.StatusOK, tasks)
}

func (server *Server) apiAgentGetTask(context *gin.Context) {
	claimedTask, err := server.tasks.ClaimNext(context.Request.Context(), currentAgentID(context))
	if errors.Is(err, task.ErrNoTasks) {
		context.JSON(http.StatusNotFound, gin.H{"error": "no tasks available in your queues"})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get task"})
		return
	}
	context.JSON(http.StatusOK, claimedTask)
}

func (server *Server) apiAgentCompleteTask(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	completedTask, err := server.tasks.Complete(context.Request.Context(), currentAgentID(context), id)
	if errors.Is(err, task.ErrNotFound) {
		context.JSON(http.StatusNotFound, gin.H{"error": "task is not assigned to you"})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to complete task"})
		return
	}
	context.JSON(http.StatusOK, completedTask)
}

func (server *Server) agentLoginPage(context *gin.Context) {
	context.HTML(http.StatusOK, "agent_login.html", gin.H{"title": "Вход для агентов"})
}

func (server *Server) agentLoginSubmit(context *gin.Context) {
	email := strings.TrimSpace(context.PostForm("email"))
	password := context.PostForm("password")
	authenticatedAgent, err := server.authenticateAgent(context, email, password)
	if err != nil {
		context.HTML(http.StatusUnauthorized, "agent_login.html", gin.H{
			"title": "Вход для агентов",
			"error": "Неверный email или пароль",
			"email": email,
		})
		return
	}
	session := sessions.Default(context)
	session.Set("agent_id", authenticatedAgent.ID)
	_ = session.Save()
	context.Redirect(http.StatusSeeOther, "/agent/tasks")
}

func (server *Server) agentLogoutSubmit(context *gin.Context) {
	session := sessions.Default(context)
	session.Delete("agent_id")
	_ = session.Save()
	context.Redirect(http.StatusSeeOther, "/agent/login")
}

type agentTaskView struct {
	task.Task
	Status      string
	CanComplete bool
}

func (server *Server) agentTasksPage(context *gin.Context) {
	requestContext := context.Request.Context()
	agentID := currentAgentID(context)
	currentAgent, err := server.agents.ByID(requestContext, agentID)
	if err != nil {
		context.Redirect(http.StatusSeeOther, "/agent/login")
		return
	}
	tasks, err := server.tasks.ListAll(requestContext)
	if err != nil {
		context.HTML(http.StatusInternalServerError, "agent_tasks.html", gin.H{
			"title":   "Задачи агента",
			"agent":   currentAgent,
			"error":   "Не удалось загрузить задачи",
			"isAdmin": currentAgent.Role == agent.RoleAdmin,
			"wide":    true,
		})
		return
	}

	views := make([]agentTaskView, 0, len(tasks))
	for _, foundTask := range tasks {
		view := agentTaskView{Task: foundTask, Status: "Ожидает агента"}
		if foundTask.Done {
			view.Status = "Выполнена"
		} else if foundTask.AssignedAgentID != nil {
			view.Status = "В работе"
			if *foundTask.AssignedAgentID == agentID {
				view.Status = "В работе у вас"
				view.CanComplete = true
			}
		}
		views = append(views, view)
	}

	var notice string
	switch context.Query("status") {
	case "claimed":
		notice = "Задача назначена вам"
	case "empty":
		notice = "В ваших очередях сейчас нет доступных задач"
	case "completed":
		notice = "Задача отмечена выполненной"
	case "unavailable":
		notice = "Эта задача не назначена вам или уже выполнена"
	}
	context.HTML(http.StatusOK, "agent_tasks.html", gin.H{
		"title":   "Задачи агента",
		"agent":   currentAgent,
		"tasks":   views,
		"notice":  notice,
		"wide":    true,
		"isAdmin": currentAgent.Role == agent.RoleAdmin,
	})
}

func (server *Server) agentGetTaskForm(context *gin.Context) {
	_, err := server.tasks.ClaimNext(context.Request.Context(), currentAgentID(context))
	if errors.Is(err, task.ErrNoTasks) {
		context.Redirect(http.StatusSeeOther, "/agent/tasks?status=empty")
		return
	}
	if err != nil {
		context.Redirect(http.StatusSeeOther, "/agent/tasks?status=empty")
		return
	}
	context.Redirect(http.StatusSeeOther, "/agent/tasks?status=claimed")
}

func (server *Server) agentCompleteTaskForm(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	if _, err := server.tasks.Complete(context.Request.Context(), currentAgentID(context), id); err != nil {
		context.Redirect(http.StatusSeeOther, "/agent/tasks?status=unavailable")
		return
	}
	context.Redirect(http.StatusSeeOther, "/agent/tasks?status=completed")
}

func (server *Server) authenticateAgent(context *gin.Context, email, password string) (*agent.Agent, error) {
	foundAgent, err := server.agents.ByEmail(context.Request.Context(), email)
	if err != nil || !auth.CheckPassword(foundAgent.PasswordHash, password) {
		return nil, errors.New("invalid credentials")
	}
	return foundAgent, nil
}

func (server *Server) respondWithAgentTokens(context *gin.Context, agentID int64) {
	requestContext := context.Request.Context()
	accessToken, err := server.auth.IssueAgentAccess(agentID)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	refreshToken, err := server.auth.IssueAgentRefresh(requestContext, agentID)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"expires_in":    server.auth.AccessTTLSeconds(),
		"token_type":    "Bearer",
	})
}
