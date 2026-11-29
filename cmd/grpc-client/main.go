package main

import (
	"context"
	"log"
	"os"
	"time"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/cluster"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {

	managers := []cluster.ManagerNode{
		{ID: "manager-1", Address: "manager-1:50051"},
		{ID: "manager-2", Address: "manager-2:50051"},
		{ID: "manager-3", Address: "manager-3:50051"},
	}

	// Identificativo del client.
	clientID := os.Getenv("CLIENT_ID")
	if clientID == "" {
		clientID = "client-123"
	}

	// Selezione deterministica del Manager responsabile.
	manager, err := cluster.SelectManager(managers, clientID)
	if err != nil {
		log.Fatalf("Errore nella selezione del Manager: %v", err)
	}

	log.Printf("Client %s assegnato a %s (%s)", clientID, manager.ID, manager.Address)

	// Connessione gRPC al Manager selezionato.
	conn, err := grpc.NewClient(manager.Address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Errore nella creazione della connessione: %v", err)
	}
	// La connessione verrà chiusa quando termina main
	defer conn.Close()

	// Creazione del client gRPC generato da Protobuf
	client := tokenbucketpb.NewTokenBucketServiceClient(conn)

	// Creazione di un contesto di 5 sec
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel() // Rilascia le risorse associate al context quando termina main

	// 1. Creazione del bucket.
	createResponse, err := client.CreateBucket(ctx, &tokenbucketpb.CreateBucketRequest{
		ClientId:   clientID,
		Capacity:   5,
		RefillRate: 0,
	})
	if err != nil {
		log.Fatalf("Errore nella creazione del bucket: %v", err)
	}

	log.Printf("Bucket creato: %t", createResponse.GetCreated())

	// 2. Consumo dei token.
	consumeResponse, err := client.ConsumeTokens(ctx, &tokenbucketpb.ConsumeRequest{
		ClientId: clientID,
		Cost:     1,
	})
	if err != nil {
		log.Fatalf("Errore nel consumo dei token: %v", err)
	}

	log.Printf("Richiesta consentita: %t", consumeResponse.GetAllowed())
	log.Printf("Token residui: %.2f", consumeResponse.GetRemainingTokens())
	log.Printf("Retry dopo: %d ms", consumeResponse.GetRetryAfterMs())
}
