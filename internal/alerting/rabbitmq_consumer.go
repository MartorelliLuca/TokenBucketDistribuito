package alerting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/messaging"
)

type RabbitMQConsumer struct {
	connection *amqp.Connection
	channel    *amqp.Channel
	queueName  string
	service    *AlertService
}

func NewRabbitMQConsumer(
	url string,
	queueName string,
	service *AlertService,
) (*RabbitMQConsumer, error) {
	if url == "" {
		return nil, errors.New("RabbitMQ URL cannot be empty")
	}
	if queueName == "" {
		return nil, errors.New("queue name cannot be empty")
	}
	if service == nil {
		return nil, errors.New("alert service cannot be nil")
	}

	connection, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connecting to RabbitMQ: %w", err)
	}

	channel, err := connection.Channel()
	if err != nil {
		connection.Close()
		return nil, fmt.Errorf("opening RabbitMQ channel: %w", err)
	}

	_, err = channel.QueueDeclare(
		queueName,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		connection.Close()
		return nil, fmt.Errorf("declaring queue: %w", err)
	}

	return &RabbitMQConsumer{
		connection: connection,
		channel:    channel,
		queueName:  queueName,
		service:    service,
	}, nil
}

// Start avvia il consumo dei messaggi.
// I messaggi vengono confermati solamente dopo l'elaborazione.
func (c *RabbitMQConsumer) Start(ctx context.Context) error {
	deliveries, err := c.channel.Consume(
		c.queueName,
		"",    // consumer tag
		false, // auto-ack disabilitato
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		return fmt.Errorf("starting RabbitMQ consumer: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil

		case delivery, ok := <-deliveries:
			if !ok {
				if ctx.Err() != nil {
					return nil
				}
				return errors.New("RabbitMQ delivery channel closed")
			}

			if err := c.handleDelivery(delivery); err != nil {
				return err
			}
		}
	}
}

func (c *RabbitMQConsumer) handleDelivery(delivery amqp.Delivery) error {
	var event messaging.Event

	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		// Messaggio malformato: non deve essere riconsegnato all'infinito.
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			return fmt.Errorf("rejecting invalid message: %w", nackErr)
		}
		return nil
	}

	alertGenerated, err := c.service.ProcessEvent(event)
	if err != nil {
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			return fmt.Errorf("rejecting event: %w", nackErr)
		}
		return nil
	}

	if alertGenerated {
		log.Printf(
			"ALERT: client %s exceeded the rejection threshold",
			event.ClientID,
		)
	}

	// ACK solamente dopo l'elaborazione corretta.
	if err := delivery.Ack(false); err != nil {
		return fmt.Errorf("acknowledging message: %w", err)
	}

	return nil
}

// Close chiude il canale e la connessione RabbitMQ.
func (c *RabbitMQConsumer) Close() error {
	var closeErr error

	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			closeErr = err
		}
	}

	if c.connection != nil {
		if err := c.connection.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}

	return closeErr
}
