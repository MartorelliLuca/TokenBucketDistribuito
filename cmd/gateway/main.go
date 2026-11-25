package main

import (
	"log"
	"net/http"
	"os"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/gateway"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/messaging"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// Indirizzo del Token Bucket Manager.
	managerAddr := os.Getenv("MANAGER_ADDR")
	if managerAddr == "" {
		managerAddr = "localhost:50051"
	}

	// Crea la connessione gRPC verso il Manager.
	conn, err := grpc.NewClient(
		managerAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("Error connecting to Manager: %v", err)
	}
	defer conn.Close()

	// Crea il client gRPC generato da Protobuf.
	grpcClient := tokenbucketpb.NewTokenBucketServiceClient(conn)

	// Crea l'adattatore che implementa TokenConsumer.
	consumer := &grpcTokenConsumer{
		client: grpcClient,
	}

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
	rabbitClient, err := messaging.NewRabbitMQClient(rabbitMQURL, queueName)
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
	log.Printf("Connected to Manager at %s", managerAddr)

	if err := server.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatalf("Error starting Gateway: %v", err)
	}
}
