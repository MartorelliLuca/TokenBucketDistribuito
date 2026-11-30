package messaging

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestRabbitMQPublishEvent(t *testing.T) {
	// Leggiamo l'indirizzo del broker dalle variabili d'ambiente.
	url := os.Getenv("RABBITMQ_URL")
	if url == "" {
		t.Skip("RABBITMQ_URL not set: skipping RabbitMQ integration test")
	}

	queueName := "token_exhausted_integration_test"

	// 1. Creiamo il client RabbitMQ.
	client, err := NewRabbitMQClient(url, queueName)
	if err != nil {
		t.Fatalf("creating RabbitMQ client: %v", err)
	}

	// Pulizia: eliminiamo la coda al termine del test.
	t.Cleanup(func() {
		_, err := client.channel.QueueDelete(queueName, false, false, false)
		if err != nil {
			t.Errorf("deleting test queue: %v", err)
		}

		if err := client.Close(); err != nil {
			t.Errorf("closing RabbitMQ client: %v", err)
		}
	})

	// 2. Svuotiamo la coda per evitare messaggi di test precedenti.
	_, err = client.channel.QueuePurge(queueName, false)
	if err != nil {
		t.Fatalf("purging test queue: %v", err)
	}

	// 3. Prepariamo un evento di prova.
	event := Event{
		ClientID:  "client-test",
		EventType: EventTypeTokenExhausted,
		Endpoint:  "/api/orders",
		Cost:      5,
		Timestamp: time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC),
	}

	// 4. Pubblichiamo l'evento.
	if err := client.PublishEvent(event); err != nil {
		t.Fatalf("publishing event: %v", err)
	}

	// 5. Recuperiamo il messaggio dalla coda.
	delivery, ok, err := client.channel.Get(queueName, true)
	if err != nil {
		t.Fatalf("retrieving message: %v", err)
	}

	if !ok {
		t.Fatal("no message found in RabbitMQ queue")
	}

	// 6. Convertiamo il JSON ricevuto nuovamente in Event.
	var receivedEvent Event

	if err := json.Unmarshal(delivery.Body, &receivedEvent); err != nil {
		t.Fatalf("decoding received event: %v", err)
	}

	// 7. Verifichiamo che l'evento ricevuto sia quello pubblicato.
	if receivedEvent != event {
		t.Errorf("received event does not match published event:\ngot:  %+v\nwant: %+v",
			receivedEvent, event)
	}
}

func TestRabbitMQConcurrentPublish(t *testing.T) {
	url := os.Getenv("RABBITMQ_URL")
	if url == "" {
		t.Skip("RABBITMQ_URL not set: skipping RabbitMQ integration test")
	}

	queueName := "token_exhausted_concurrent_test"

	client, err := NewRabbitMQClient(url, queueName)
	if err != nil {
		t.Fatalf("creating RabbitMQ client: %v", err)
	}

	t.Cleanup(func() {
		client.mu.Lock()
		_, deleteErr := client.channel.QueueDelete(queueName, false, false, false)
		client.mu.Unlock()

		if deleteErr != nil {
			t.Errorf("deleting test queue: %v", deleteErr)
		}

		if err := client.Close(); err != nil {
			t.Errorf("closing RabbitMQ client: %v", err)
		}
	})

	const goroutines = 50

	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()

			event := Event{
				ClientID:  fmt.Sprintf("client-%d", i),
				EventType: EventTypeTokenExhausted,
				Endpoint:  "/api/orders",
				Cost:      5,
				Timestamp: time.Now(),
			}

			if err := client.PublishEvent(event); err != nil {
				errCh <- err
			}
		}(i)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("publishing event concurrently: %v", err)
	}

	// Verifichiamo che siano stati pubblicati tutti i messaggi.
	var received int

	for {
		_, ok, err := client.channel.Get(queueName, true)
		if err != nil {
			t.Fatalf("retrieving message: %v", err)
		}

		if !ok {
			break
		}

		received++
	}

	if received != goroutines {
		t.Errorf("received %d messages, want %d", received, goroutines)
	}
}
