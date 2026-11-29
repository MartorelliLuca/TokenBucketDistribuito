package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strings"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/manager"
	"google.golang.org/grpc"
)

func main() {

	managerID := strings.TrimSpace(os.Getenv("MANAGER_ID"))
	if managerID == "" {
		managerID = "manager-1"
	}

	managerPort := strings.TrimSpace(os.Getenv("MANAGER_PORT"))
	if managerPort == "" {
		managerPort = "50051"
	}

	if err := validatePort(managerPort); err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}

	address := net.JoinHostPort("", managerPort)

	// Apriamo una porta TCP sulla quale il server riceverà le richieste.
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatalf("Manager %s failed to listen: %v", managerID, err)
	}

	// Creiamo il Manager che gestirà i bucket dei client.
	tokenManager := manager.NewManager()

	// Creiamo il server gRPC associandolo al Manager.
	grpcServer := grpc.NewServer()

	// Registriamo il servizio gRPC.
	server := manager.NewGRPCServer(tokenManager)
	tokenbucketpb.RegisterTokenBucketServiceServer(grpcServer, server)

	log.Printf("Token Bucket Manager %s listening on port %s", managerID, managerPort)

	// Avviamo il server: rimarrà in ascolto delle richieste.
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("Manager %s failed to serve: %v", managerID, err)
	}

}

// Costruisce l'indirizzo TCP utilizzando una porta valida.
func validatePort(port string) error {
	var portNumber int

	if _, err := fmt.Sscanf(port, "%d", &portNumber); err != nil {
		return fmt.Errorf("invalid manager port %q", port)
	}

	if portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("manager port out of range: %s", port)
	}

	return nil
}
