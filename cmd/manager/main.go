package main

import (
	"log"
	"net"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/manager"
	"google.golang.org/grpc"
)

func main() {
	// Apriamo una porta TCP sulla quale il server riceverà le richieste.
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// Creiamo il Manager che gestirà i bucket dei client.
	tokenManager := manager.NewManager()

	// Creiamo il server gRPC associandolo al Manager.
	grpcServer := grpc.NewServer()

	// Registriamo il servizio gRPC.
	server := manager.NewGRPCServer(tokenManager)
	tokenbucketpb.RegisterTokenBucketServiceServer(grpcServer, server)

	log.Println("Token Bucket Manager listening on port 50051")

	// Avviamo il server: rimarrà in ascolto delle richieste.
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
