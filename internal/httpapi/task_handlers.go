package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"golang/internal/task"
)

type taskInput struct {
	Title       string  `json:"title" form:"title" binding:"required,min=3"`
	Description string  `json:"description" form:"description"`
	Priority    string  `json:"priority" form:"priority"`
	ImageURL    *string `json:"image_url" form:"image_url"`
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
	limitTaskImageUpload(context)
	input := taskInput{Priority: "medium"}
	if err := context.ShouldBind(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !task.ValidPriority(input.Priority) {
		context.JSON(http.StatusUnprocessableEntity, gin.H{"error": "priority must be low, medium or high"})
		return
	}

	uploadedImage, err := readTaskImage(context)
	if err != nil {
		respondImageError(context, err)
		return
	}
	defer closeTaskImage(uploadedImage)

	createdTask, err := server.taskService.Create(context.Request.Context(), currentUserID(context), task.Input{
		Title:       strings.TrimSpace(input.Title),
		Description: strings.TrimSpace(input.Description),
		Priority:    input.Priority,
		ImageURL:    input.ImageURL,
		Image:       uploadedImage,
	})
	if isImageError(err) {
		respondImageError(context, err)
		return
	}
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
	requestContext := context.Request.Context()
	userID := currentUserID(context)
	existingTask, err := server.tasks.Get(requestContext, userID, id)
	if errors.Is(err, task.ErrNotFound) {
		context.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get task"})
		return
	}

	limitTaskImageUpload(context)
	input := taskInput{
		Title:       existingTask.Title,
		Description: existingTask.Description,
		Priority:    string(existingTask.Priority),
		ImageURL:    existingTask.ImageUrl,
	}
	if err := context.ShouldBind(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !task.ValidPriority(input.Priority) {
		context.JSON(http.StatusUnprocessableEntity, gin.H{"error": "priority must be low, medium or high"})
		return
	}

	uploadedImage, err := readTaskImage(context)
	if err != nil {
		respondImageError(context, err)
		return
	}
	defer closeTaskImage(uploadedImage)

	updatedTask, err := server.taskService.Update(requestContext, existingTask, task.Input{
		Title:       strings.TrimSpace(input.Title),
		Description: strings.TrimSpace(input.Description),
		Priority:    input.Priority,
		ImageURL:    input.ImageURL,
		Image:       uploadedImage,
	})
	if isImageError(err) {
		respondImageError(context, err)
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
	err := server.taskService.Delete(context.Request.Context(), currentUserID(context), id)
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

func (server *Server) tasksPage(context *gin.Context) {
	server.renderTasksPage(context, http.StatusOK, "")
}

func (server *Server) renderTasksPage(context *gin.Context, status int, errorMessage string) {
	requestContext := context.Request.Context()
	userID := currentUserID(context)

	tasks, err := server.tasks.List(requestContext, userID)
	if err != nil {
		context.HTML(http.StatusInternalServerError, "tasks.html", gin.H{"title": "Задачи", "error": "Не удалось загрузить задачи"})
		return
	}
	pdfURLs, err := server.tasks.PDFURLs(requestContext, userID)
	if err != nil {
		context.HTML(http.StatusInternalServerError, "tasks.html", gin.H{"title": "Задачи", "error": "Не удалось загрузить PDF задач"})
		return
	}
	currentUser, _ := server.users.ByID(requestContext, userID)

	context.HTML(status, "tasks.html", gin.H{
		"title": "Задачи",
		"tasks":   tasks,
		"pdfURLs": pdfURLs,
		"user":    currentUser,
		"error": errorMessage,
		"wide":  true,
	})
}

func (server *Server) taskCreateForm(context *gin.Context) {
	limitTaskImageUpload(context)
	title := strings.TrimSpace(context.PostForm("title"))
	description := strings.TrimSpace(context.PostForm("description"))
	priority := context.PostForm("priority")
	if priority == "" {
		priority = "medium"
	}
	if len(title) < 3 || !task.ValidPriority(priority) {
		server.renderTasksPage(context, http.StatusUnprocessableEntity, "Введите название от 3 символов и корректный приоритет")
		return
	}

	uploadedImage, err := readTaskImage(context)
	if err != nil {
		server.renderTasksPage(context, imageErrorStatus(err), imageErrorMessage(err))
		return
	}
	defer closeTaskImage(uploadedImage)
	if _, err := server.taskService.Create(context.Request.Context(), currentUserID(context), task.Input{
		Title:       title,
		Description: description,
		Priority:    priority,
		Image:       uploadedImage,
	}); err != nil {
		if isImageError(err) {
			server.renderTasksPage(context, imageErrorStatus(err), imageErrorMessage(err))
			return
		}
		server.renderTasksPage(context, http.StatusInternalServerError, "Не удалось создать задачу")
		return
	}
	context.Redirect(http.StatusSeeOther, "/tasks")
}

func (server *Server) taskDeleteForm(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	_ = server.taskService.Delete(context.Request.Context(), currentUserID(context), id)
	context.Redirect(http.StatusSeeOther, "/tasks")
}

func respondImageError(context *gin.Context, err error) {
	context.JSON(imageErrorStatus(err), gin.H{"error": imageErrorMessage(err)})
}

func isImageError(err error) bool {
	return errors.Is(err, task.ErrImageTooLarge) || errors.Is(err, task.ErrInvalidImage)
}

func imageErrorStatus(err error) int {
	if errors.Is(err, task.ErrImageTooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusUnprocessableEntity
}

func imageErrorMessage(err error) string {
	if errors.Is(err, task.ErrImageTooLarge) {
		return "Изображение должно быть не больше 5 МБ"
	}
	return "Допускаются только корректные JPEG, PNG и GIF"
}

func parseID(context *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(context.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		if context.ContentType() == "application/json" || strings.Contains(context.FullPath(), "/api") {
			context.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		} else if strings.HasPrefix(context.FullPath(), "/agent/") {
			context.Redirect(http.StatusSeeOther, "/agent/tasks")
		} else {
			context.Redirect(http.StatusSeeOther, "/tasks")
		}
		return 0, false
	}
	return id, true
}
