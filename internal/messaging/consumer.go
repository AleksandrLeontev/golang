package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"golang/internal/task"
)

type TaskPDFGenerator interface {
	Generate(context context.Context, taskID int64) error
}

func RunTaskPDFConsumer(parentContext context.Context, url string, generator TaskPDFGenerator, logger *slog.Logger) error {
	for {
		if parentContext.Err() != nil {
			return nil
		}
		if err := consumeTaskCreated(parentContext, url, generator, logger); err != nil && parentContext.Err() == nil {
			logger.Error("AMQP consumer stopped", "error", err)
			select {
			case <-time.After(reconnectDelay * time.Second):
			case <-parentContext.Done():
				return nil
			}
			continue
		}
		return nil
	}
}

func consumeTaskCreated(parentContext context.Context, url string, generator TaskPDFGenerator, logger *slog.Logger) error {
	connection, err := amqp.DialConfig(url, amqp.Config{Dial: amqp.DefaultDial(connectionTimeout * time.Second)})
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer connection.Close()

	channel, err := connection.Channel()
	if err != nil {
		return fmt.Errorf("open AMQP channel: %w", err)
	}
	defer channel.Close()
	if err := declareTopology(channel); err != nil {
		return err
	}
	if err := channel.Qos(1, 0, false); err != nil {
		return fmt.Errorf("configure AMQP prefetch: %w", err)
	}
	deliveries, err := channel.Consume(taskPDFQueue, "pdf-generator", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume task PDF queue: %w", err)
	}
	connectionErrors := connection.NotifyClose(make(chan *amqp.Error, 1))
	logger.Info("PDF generator is waiting for tasks", "queue", taskPDFQueue)

	for {
		select {
		case <-parentContext.Done():
			return nil
		case err := <-connectionErrors:
			if err != nil {
				return err
			}
			return io.EOF
		case delivery, ok := <-deliveries:
			if !ok {
				return io.EOF
			}
			if err := handleDelivery(parentContext, delivery, generator, logger); err != nil {
				return err
			}
		}
	}
}

func handleDelivery(parentContext context.Context, delivery amqp.Delivery, generator TaskPDFGenerator, logger *slog.Logger) error {
	var message taskCreatedMessage
	if err := json.Unmarshal(delivery.Body, &message); err != nil || message.TaskID <= 0 {
		logger.Error("discard invalid task created message", "error", err, "body", string(delivery.Body))
		return delivery.Ack(false)
	}

	messageContext, cancel := context.WithTimeout(parentContext, 30*time.Second)
	err := generator.Generate(messageContext, message.TaskID)
	cancel()
	if errors.Is(err, task.ErrNotFound) {
		logger.Info("skip PDF generation for missing task", "task_id", message.TaskID)
		return delivery.Ack(false)
	}
	if err != nil {
		logger.Error("generate task PDF", "error", err, "task_id", message.TaskID)
		if nackErr := delivery.Nack(false, true); nackErr != nil {
			return nackErr
		}
		select {
		case <-time.After(messageRetryDelay * time.Second):
			return nil
		case <-parentContext.Done():
			return nil
		}
	}
	if err := delivery.Ack(false); err != nil {
		return err
	}
	logger.Info("task PDF generated", "task_id", message.TaskID)
	return nil
}
