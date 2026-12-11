package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/cluster"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/gateway"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/messaging"
)

func main() {
	// Carica la configurazione dei Manager.
	managers, err := cluster.LoadManagersFromEnv()
	if err != nil {
		log.Fatalf("Error loading managers: %v", err)
	}

	// Crea il consumer distribuito.
	consumer, err := NewClusterTokenConsumer(managers)
	if err != nil {
		log.Fatalf("Error creating cluster consumer: %v", err)
	}
	defer consumer.Close()

	// Legge la configurazione di RabbitMQ.
	rabbitMQURL := os.Getenv("RABBITMQ_URL")
	if rabbitMQURL == "" {
		log.Fatal("RABBITMQ_URL environment variable is required")
	}

	queueName := os.Getenv("RABBITMQ_QUEUE")
	if queueName == "" {
		queueName = "token_exhausted"
	}

	// Crea il client RabbitMQ.
	rabbitClient, err := messaging.NewRabbitMQClient(
		rabbitMQURL,
		queueName,
	)
	if err != nil {
		log.Fatalf("Error connecting to RabbitMQ: %v", err)
	}
	defer rabbitClient.Close()

	// Inizializza il Gateway.
	gw := gateway.New(consumer, rabbitClient)
	gatewayHandler := gw.Handler()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf(
			"Request handled by Gateway %s: %s %s",
			os.Getenv("HOSTNAME"),
			r.Method,
			r.URL.Path,
		)

		gatewayHandler.ServeHTTP(w, r)
	})

	// Avvia il server HTTP.
	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Println("Gateway listening on port 8080")

	for _, manager := range managers {
		log.Printf(
			"Configured Manager: %s at %s",
			manager.ID,
			manager.Address,
		)
	}

	if err := server.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatalf("Error starting Gateway: %v", err)
	}
}
