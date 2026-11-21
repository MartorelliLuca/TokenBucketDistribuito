package main

import (
	"context"
	"log"
	"time"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// Connessione al Manager tramite gRPC.
	conn, err := grpc.NewClient(
		"localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("Errore nella connessione al Manager: %v", err)
	}
	defer conn.Close()

	// Creazione del client gRPC generato da Protobuf.
	client := tokenbucketpb.NewTokenBucketServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	clientID := "client-123"

	// 1. Creazione del bucket.
	createResponse, err := client.CreateBucket(ctx, &tokenbucketpb.CreateBucketRequest{
		ClientId:   clientID,
		Capacity:   10,
		RefillRate: 2,
	})
	if err != nil {
		log.Fatalf("Errore nella creazione del bucket: %v", err)
	}

	log.Printf("Bucket creato: %t", createResponse.GetCreated())

	// 2. Consumo dei token.
	consumeResponse, err := client.ConsumeTokens(ctx, &tokenbucketpb.ConsumeRequest{
		ClientId: clientID,
		Cost:     3,
	})
	if err != nil {
		log.Fatalf("Errore nel consumo dei token: %v", err)
	}

	log.Printf("Richiesta consentita: %t", consumeResponse.GetAllowed())
	log.Printf("Token residui: %.2f", consumeResponse.GetRemainingTokens())
	log.Printf("Retry dopo: %d ms", consumeResponse.GetRetryAfterMs())
}
