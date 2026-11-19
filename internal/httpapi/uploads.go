package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

const maxImageSize = 5 << 20

var (
	ErrImageTooLarge = errors.New("image is larger than 5 MB")
	ErrInvalidImage  = errors.New("image must be a valid JPEG, PNG or GIF")
)

func (server *Server) saveTaskImage(context *gin.Context) (*string, error) {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, maxImageSize+(1<<20))
	fileHeader, err := context.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
		return nil, nil
	}
	if err != nil {
		return nil, ErrInvalidImage
	}
	if fileHeader.Size > maxImageSize {
		return nil, ErrImageTooLarge
	}
	return server.saveImageFile(fileHeader)
}

func (server *Server) saveImageFile(fileHeader *multipart.FileHeader) (*string, error) {
	source, err := fileHeader.Open()
	if err != nil {
		return nil, err
	}
	defer source.Close()

	if _, _, err := image.DecodeConfig(source); err != nil {
		return nil, ErrInvalidImage
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return nil, err
	}
	extension := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if extension != ".jpg" && extension != ".jpeg" && extension != ".png" && extension != ".gif" {
		extension = ".image"
	}
	filename := hex.EncodeToString(randomBytes) + extension
	if err := os.MkdirAll(server.config.UploadDirectory, 0o755); err != nil {
		return nil, err
	}

	destinationPath := filepath.Join(server.config.UploadDirectory, filename)
	destination, err := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	written, copyErr := io.CopyN(destination, source, maxImageSize+1)
	closeErr := destination.Close()
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		_ = os.Remove(destinationPath)
		return nil, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destinationPath)
		return nil, closeErr
	}
	if written > maxImageSize {
		_ = os.Remove(destinationPath)
		return nil, ErrImageTooLarge
	}

	imageURL := "/uploads/" + filename
	return &imageURL, nil
}

func (server *Server) removeTaskImage(imageURL *string) {
	if imageURL == nil || !strings.HasPrefix(*imageURL, "/uploads/") {
		return
	}
	filename := strings.TrimPrefix(*imageURL, "/uploads/")
	if filename == "" || filename != filepath.Base(filename) {
		return
	}
	_ = os.Remove(filepath.Join(server.config.UploadDirectory, filename))
}
