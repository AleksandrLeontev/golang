package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type taskCreatedMessage struct {
	TaskID int64 `json:"task_id"`
}

type TaskPublisher struct {
	url        string
	mutex      sync.Mutex
	connection *amqp.Connection
	channel    *amqp.Channel
}

func NewTaskPublisher(url string) (*TaskPublisher, error) {
	publisher := &TaskPublisher{url: url}
	publisher.mutex.Lock()
	err := publisher.connectLocked()
	publisher.mutex.Unlock()
	if err != nil {
		return nil, err
	}
	return publisher, nil
}

func (publisher *TaskPublisher) PublishTaskCreated(context context.Context, taskID int64) error {
	body, err := json.Marshal(taskCreatedMessage{TaskID: taskID})
	if err != nil {
		return fmt.Errorf("encode task created message: %w", err)
	}

	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()

	var lastError error
	for attempt := 0; attempt < 2; attempt++ {
		if publisher.channel == nil {
			if err := publisher.connectLocked(); err != nil {
				lastError = err
				continue
			}
		}
		if err := publisher.publishLocked(context, taskID, body); err != nil {
			lastError = err
			publisher.closeLocked()
			continue
		}
		return nil
	}
	return fmt.Errorf("publish task %d created event: %w", taskID, lastError)
}

func (publisher *TaskPublisher) publishLocked(context context.Context, taskID int64, body []byte) error {
	confirmations := publisher.channel.NotifyPublish(make(chan amqp.Confirmation, 1))
	if err := publisher.channel.PublishWithContext(
		context,
		tasksExchange,
		taskCreatedKey,
		true,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    strconv.FormatInt(taskID, 10),
			Timestamp:    time.Now(),
			Body:         body,
		},
	); err != nil {
		return err
	}

	select {
	case confirmation := <-confirmations:
		if !confirmation.Ack {
			return fmt.Errorf("broker rejected task created event")
		}
		return nil
	case <-context.Done():
		return context.Err()
	}
}

func (publisher *TaskPublisher) connectLocked() error {
	connection, err := amqp.DialConfig(publisher.url, amqp.Config{Dial: amqp.DefaultDial(connectionTimeout * time.Second)})
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	channel, err := connection.Channel()
	if err != nil {
		_ = connection.Close()
		return fmt.Errorf("open AMQP channel: %w", err)
	}
	if err := declareTopology(channel); err != nil {
		_ = channel.Close()
		_ = connection.Close()
		return err
	}
	if err := channel.Confirm(false); err != nil {
		_ = channel.Close()
		_ = connection.Close()
		return fmt.Errorf("enable publisher confirms: %w", err)
	}
	publisher.connection = connection
	publisher.channel = channel
	return nil
}

func (publisher *TaskPublisher) Close() error {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	return publisher.closeLocked()
}

func (publisher *TaskPublisher) closeLocked() error {
	var closeError error
	if publisher.channel != nil {
		closeError = publisher.channel.Close()
		publisher.channel = nil
	}
	if publisher.connection != nil {
		if err := publisher.connection.Close(); closeError == nil {
			closeError = err
		}
		publisher.connection = nil
	}
	return closeError
}
