package messaging

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	tasksExchange     = "tasks"
	taskCreatedKey    = "task.created"
	taskPDFQueue      = "task.pdf.generation"
	connectionTimeout = 10
	reconnectDelay    = 5
	messageRetryDelay = 2
)

func declareTopology(channel *amqp.Channel) error {
	if err := channel.ExchangeDeclare(tasksExchange, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare tasks exchange: %w", err)
	}
	if _, err := channel.QueueDeclare(taskPDFQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare task PDF queue: %w", err)
	}
	if err := channel.QueueBind(taskPDFQueue, taskCreatedKey, tasksExchange, false, nil); err != nil {
		return fmt.Errorf("bind task PDF queue: %w", err)
	}
	return nil
}
