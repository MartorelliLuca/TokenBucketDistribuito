package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/cluster"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/gateway"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/messaging"
)

func main() {
	// Carica la configurazione dei Manager.
	managers, err := loadManagers()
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

	// Avvia il server HTTP.
	server := &http.Server{
		Addr:    ":8080",
		Handler: gw.Handler(),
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

func loadManagers() ([]cluster.ManagerNode, error) {
	managersConfig := os.Getenv("MANAGERS")

	// Compatibilità temporanea con la configurazione precedente.
	if managersConfig == "" {
		managerAddr := os.Getenv("MANAGER_ADDR")
		if managerAddr == "" {
			managerAddr = "localhost:50051"
		}

		return []cluster.ManagerNode{
			{
				ID:      "manager-1",
				Address: managerAddr,
			},
		}, nil
	}

	var managers []cluster.ManagerNode

	entries := strings.Split(managersConfig, ",")

	for _, entry := range entries {
		id, address, found := strings.Cut(
			strings.TrimSpace(entry),
			"=",
		)

		if !found || strings.TrimSpace(id) == "" ||
			strings.TrimSpace(address) == "" {
			return nil, fmt.Errorf(
				"invalid manager configuration: %q",
				entry,
			)
		}

		managers = append(managers, cluster.ManagerNode{
			ID:      strings.TrimSpace(id),
			Address: strings.TrimSpace(address),
		})
	}

	return managers, nil
}
