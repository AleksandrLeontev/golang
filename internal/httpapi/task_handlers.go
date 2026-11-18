package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"golang/internal/task"
)

// ---------- REST API ----------

type taskInput struct {
	Title string `json:"title" binding:"required,min=3"`
	Done  bool   `json:"done"`
}

func (server *Server) apiListTasks(context *gin.Context) {
	tasks, err := server.tasks.List(context.Request.Context(), currentUserID(context))
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list tasks"})
		return
	}
	context.JSON(http.StatusOK, tasks)
}

func (server *Server) apiGetTask(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	foundTask, err := server.tasks.Get(context.Request.Context(), currentUserID(context), id)
	if err != nil {
		context.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	context.JSON(http.StatusOK, foundTask)
}

func (server *Server) apiCreateTask(context *gin.Context) {
	var input taskInput
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	createdTask, err := server.tasks.Create(context.Request.Context(), currentUserID(context), input.Title)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create task"})
		return
	}
	context.JSON(http.StatusCreated, createdTask)
}

func (server *Server) apiUpdateTask(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	var input taskInput
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updatedTask, err := server.tasks.Update(context.Request.Context(), currentUserID(context), id, input.Title, input.Done)
	if errors.Is(err, task.ErrNotFound) {
		context.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update task"})
		return
	}
	context.JSON(http.StatusOK, updatedTask)
}

func (server *Server) apiDeleteTask(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	err := server.tasks.Delete(context.Request.Context(), currentUserID(context), id)
	if errors.Is(err, task.ErrNotFound) {
		context.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete task"})
		return
	}
	context.Status(http.StatusNoContent)
}

// ---------- HTML-страницы ----------

func (server *Server) tasksPage(context *gin.Context) {
	requestContext := context.Request.Context()
	userID := currentUserID(context)

	tasks, err := server.tasks.List(requestContext, userID)
	if err != nil {
		context.HTML(http.StatusInternalServerError, "tasks.html", gin.H{"title": "Задачи", "error": "Не удалось загрузить задачи"})
		return
	}
	user, _ := server.users.ByID(requestContext, userID)

	context.HTML(http.StatusOK, "tasks.html", gin.H{
		"title": "Задачи",
		"tasks": tasks,
		"user":  user,
	})
}

func (server *Server) taskCreateForm(context *gin.Context) {
	title := strings.TrimSpace(context.PostForm("title"))
	if len(title) >= 3 {
		_, _ = server.tasks.Create(context.Request.Context(), currentUserID(context), title)
	}
	context.Redirect(http.StatusSeeOther, "/tasks")
}

func (server *Server) taskToggleForm(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	requestContext := context.Request.Context()
	userID := currentUserID(context)

	if existingTask, err := server.tasks.Get(requestContext, userID, id); err == nil {
		_, _ = server.tasks.Update(requestContext, userID, id, existingTask.Title, !existingTask.Done)
	}
	context.Redirect(http.StatusSeeOther, "/tasks")
}

func (server *Server) taskDeleteForm(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	_ = server.tasks.Delete(context.Request.Context(), currentUserID(context), id)
	context.Redirect(http.StatusSeeOther, "/tasks")
}

// ---------- helpers ----------

func parseID(context *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(context.Param("id"), 10, 64)
	if err != nil {
		if context.ContentType() == "application/json" || strings.HasPrefix(context.FullPath(), "/api/") {
			context.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		} else {
			context.Redirect(http.StatusSeeOther, "/tasks")
		}
		return 0, false
	}
	return id, true
}
