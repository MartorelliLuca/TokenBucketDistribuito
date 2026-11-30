package messaging

import (
	"context"
	"fmt"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQClient gestisce la connessione con RabbitMQ
// e il canale utilizzato per le operazioni AMQP.
type RabbitMQClient struct {
	connection *amqp.Connection
	channel    *amqp.Channel
	queueName  string
	mu         sync.Mutex
}

// NewRabbitMQClient crea una connessione, apre un canale
// e dichiara la coda su RabbitMQ.
func NewRabbitMQClient(url string, queueName string) (*RabbitMQClient, error) {
	// 1. Connessione al broker RabbitMQ.
	connection, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connection to RabbitMQ failed: %w", err)
	}

	// 2. Apertura di un canale.
	channel, err := connection.Channel()
	if err != nil {
		connection.Close()
		return nil, fmt.Errorf("opening RabbitMQ channel failed: %w", err)
	}

	// 3. Dichiarazione della coda.
	_, err = channel.QueueDeclare(
		queueName, // Nome della coda
		true,      // Durable: sopravvive al riavvio del broker
		false,     // Auto-delete: non eliminare quando non usata
		false,     // Exclusive: condivisibile tra connessioni
		false,     // No-wait: attendi la risposta del broker
		nil,       // Proprietà aggiuntive
	)
	if err != nil {
		channel.Close()
		connection.Close()
		return nil, fmt.Errorf("declaring RabbitMQ queue failed: %w", err)
	}

	return &RabbitMQClient{
		connection: connection,
		channel:    channel,
		queueName:  queueName,
	}, nil
}

// Close chiude il canale e la connessione con RabbitMQ.
func (client *RabbitMQClient) Close() error {
	client.mu.Lock()
	defer client.mu.Unlock()
	if err := client.channel.Close(); err != nil {
		client.connection.Close()
		return fmt.Errorf("closing RabbitMQ channel failed: %w", err)
	}

	if err := client.connection.Close(); err != nil {
		return fmt.Errorf("closing RabbitMQ connection failed: %w", err)
	}

	return nil
}

// PublishEvent serializza e pubblica un evento
// sulla coda RabbitMQ associata al client.
func (client *RabbitMQClient) PublishEvent(event Event) error {
	// 1. Convertiamo l'evento in JSON.
	body, err := event.Serialize()
	if err != nil {
		return fmt.Errorf("serializing event failed: %w", err)
	}

	client.mu.Lock()
	defer client.mu.Unlock()

	// 2. Pubblicazione del messaggio.
	err = client.channel.PublishWithContext(
		context.Background(),
		"",               // Exchange predefinito
		client.queueName, // Nome della coda destinataria
		false,            // Mandatory
		false,            // Immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         body,
		},
	)
	if err != nil {
		return fmt.Errorf("publishing event failed: %w", err)
	}

	return nil
}
