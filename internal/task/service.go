package task

import (
	"context"
	"errors"
	"io"
)

type ImageContent interface {
	io.Reader
	io.Seeker
	io.Closer
}

type Image struct {
	Content  ImageContent
	Filename string
}

type ImageStore interface {
	Save(image Image) (*string, error)
	Remove(imageURL *string)
}

type CreatedPublisher interface {
	PublishTaskCreated(context context.Context, taskID int64) error
}

type Input struct {
	Title       string
	Description string
	Priority    string
	ImageURL    *string
	Image       *Image
}

type Service struct {
	store     *Store
	images    ImageStore
	publisher CreatedPublisher
}

func NewService(store *Store, images ImageStore, publisher CreatedPublisher) *Service {
	return &Service{store: store, images: images, publisher: publisher}
}

func (service *Service) Create(context context.Context, userID int64, input Input) (*Task, error) {
	uploadedImage, err := service.saveImage(input.Image)
	if err != nil {
		return nil, err
	}
	imageURL := input.ImageURL
	if uploadedImage != nil {
		imageURL = uploadedImage
	}

	createdTask, err := service.store.Create(
		context,
		userID,
		input.Title,
		input.Description,
		imageURL,
		input.Priority,
	)
	if err != nil {
		service.images.Remove(uploadedImage)
		return nil, err
	}
	if err := service.publisher.PublishTaskCreated(context, createdTask.ID); err != nil {
		return nil, err
	}
	return createdTask, nil
}

func (service *Service) Update(context context.Context, existingTask *Task, input Input) (*Task, error) {
	uploadedImage, err := service.saveImage(input.Image)
	if err != nil {
		return nil, err
	}
	imageURL := input.ImageURL
	if uploadedImage != nil {
		imageURL = uploadedImage
	}

	updatedTask, err := service.store.Update(
		context,
		existingTask.UserID,
		existingTask.ID,
		input.Title,
		input.Description,
		imageURL,
		input.Priority,
	)
	if err != nil {
		service.images.Remove(uploadedImage)
		return nil, err
	}
	if uploadedImage != nil {
		service.images.Remove(existingTask.ImageUrl)
	}
	return updatedTask, nil
}

func (service *Service) Delete(context context.Context, userID, id int64) error {
	existingTask, err := service.store.Get(context, userID, id)
	if err != nil {
		return err
	}
	existingPDF, err := service.store.PDF(context, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if err := service.store.Delete(context, userID, id); err != nil {
		return err
	}
	service.images.Remove(existingTask.ImageUrl)
	if existingPDF != nil {
		service.images.Remove(&existingPDF.PdfUrl)
	}
	return nil
}

func (service *Service) saveImage(image *Image) (*string, error) {
	if image == nil {
		return nil, nil
	}
	return service.images.Save(*image)
}
