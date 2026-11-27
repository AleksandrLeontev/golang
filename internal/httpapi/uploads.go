package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"golang/internal/task"
)

func readTaskImage(context *gin.Context) (*task.Image, error) {
	fileHeader, err := context.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
		return nil, nil
	}
	if err != nil {
		return nil, task.ErrInvalidImage
	}
	if fileHeader.Size > task.MaxImageSize {
		return nil, task.ErrImageTooLarge
	}
	content, err := fileHeader.Open()
	if err != nil {
		return nil, err
	}
	return &task.Image{Content: content, Filename: fileHeader.Filename}, nil
}

func closeTaskImage(image *task.Image) {
	if image != nil {
		_ = image.Content.Close()
	}
}

func limitTaskImageUpload(context *gin.Context) {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, task.MaxImageSize+(1<<20))
}
