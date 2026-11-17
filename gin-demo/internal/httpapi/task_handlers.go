package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-demo/internal/task"
)

// ---------- REST API ----------

type taskInput struct {
	Title string `json:"title" binding:"required,min=3"`
	Done  bool   `json:"done"`
}

func (s *Server) apiListTasks(c *gin.Context) {
	tasks, err := s.tasks.List(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list tasks"})
		return
	}
	c.JSON(http.StatusOK, tasks)
}

func (s *Server) apiGetTask(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	t, err := s.tasks.Get(c.Request.Context(), currentUserID(c), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	c.JSON(http.StatusOK, t)
}

func (s *Server) apiCreateTask(c *gin.Context) {
	var in taskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	t, err := s.tasks.Create(c.Request.Context(), currentUserID(c), in.Title)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create task"})
		return
	}
	c.JSON(http.StatusCreated, t)
}

func (s *Server) apiUpdateTask(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in taskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	t, err := s.tasks.Update(c.Request.Context(), currentUserID(c), id, in.Title, in.Done)
	if errors.Is(err, task.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update task"})
		return
	}
	c.JSON(http.StatusOK, t)
}

func (s *Server) apiDeleteTask(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	err := s.tasks.Delete(c.Request.Context(), currentUserID(c), id)
	if errors.Is(err, task.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete task"})
		return
	}
	c.Status(http.StatusNoContent)
}

// ---------- HTML-страницы ----------

func (s *Server) tasksPage(c *gin.Context) {
	ctx := c.Request.Context()
	uid := currentUserID(c)

	tasks, err := s.tasks.List(ctx, uid)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "tasks.html", gin.H{"title": "Задачи", "error": "Не удалось загрузить задачи"})
		return
	}
	u, _ := s.users.ByID(ctx, uid)

	c.HTML(http.StatusOK, "tasks.html", gin.H{
		"title": "Задачи",
		"tasks": tasks,
		"user":  u,
	})
}

func (s *Server) taskCreateForm(c *gin.Context) {
	title := strings.TrimSpace(c.PostForm("title"))
	if len(title) >= 3 {
		_, _ = s.tasks.Create(c.Request.Context(), currentUserID(c), title)
	}
	c.Redirect(http.StatusSeeOther, "/tasks")
}

func (s *Server) taskToggleForm(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	uid := currentUserID(c)

	if t, err := s.tasks.Get(ctx, uid, id); err == nil {
		_, _ = s.tasks.Update(ctx, uid, id, t.Title, !t.Done)
	}
	c.Redirect(http.StatusSeeOther, "/tasks")
}

func (s *Server) taskDeleteForm(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	_ = s.tasks.Delete(c.Request.Context(), currentUserID(c), id)
	c.Redirect(http.StatusSeeOther, "/tasks")
}

// ---------- helpers ----------

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		if c.ContentType() == "application/json" || strings.HasPrefix(c.FullPath(), "/api/") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		} else {
			c.Redirect(http.StatusSeeOther, "/tasks")
		}
		return 0, false
	}
	return id, true
}
