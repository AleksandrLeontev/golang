package task

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const MaxImageSize = 5 << 20

var (
	ErrImageTooLarge = errors.New("image is larger than 5 MB")
	ErrInvalidImage  = errors.New("image must be a valid JPEG, PNG or GIF")
)

type FileImageStore struct {
	directory string
}

func NewFileImageStore(directory string) *FileImageStore {
	return &FileImageStore{directory: directory}
}

func (store *FileImageStore) Save(taskImage Image) (*string, error) {
	if _, _, err := image.DecodeConfig(taskImage.Content); err != nil {
		return nil, ErrInvalidImage
	}
	if _, err := taskImage.Content.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return nil, err
	}
	extension := strings.ToLower(filepath.Ext(taskImage.Filename))
	if extension != ".jpg" && extension != ".jpeg" && extension != ".png" && extension != ".gif" {
		extension = ".image"
	}
	filename := hex.EncodeToString(randomBytes) + extension
	if err := os.MkdirAll(store.directory, 0o755); err != nil {
		return nil, err
	}

	destinationPath := filepath.Join(store.directory, filename)
	destination, err := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	written, copyErr := io.CopyN(destination, taskImage.Content, MaxImageSize+1)
	closeErr := destination.Close()
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		_ = os.Remove(destinationPath)
		return nil, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destinationPath)
		return nil, closeErr
	}
	if written > MaxImageSize {
		_ = os.Remove(destinationPath)
		return nil, ErrImageTooLarge
	}

	imageURL := "/uploads/" + filename
	return &imageURL, nil
}

func (store *FileImageStore) Remove(imageURL *string) {
	if imageURL == nil || !strings.HasPrefix(*imageURL, "/uploads/") {
		return
	}
	filename := strings.TrimPrefix(*imageURL, "/uploads/")
	if filename == "" || filename != filepath.Base(filename) {
		return
	}
	_ = os.Remove(filepath.Join(store.directory, filename))
}
