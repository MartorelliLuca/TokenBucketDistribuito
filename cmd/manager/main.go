package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/manager"
	redisstore "github.com/MartorelliLuca/TokenBucketDistribuito/internal/redis"
	goredis "github.com/redis/go-redis/v9"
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

	redisAddr := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	if redisAddr == "" {
		log.Fatal("REDIS_ADDR is required")
	}

	// Connessione a Redis.
	redisClient := goredis.NewClient(&goredis.Options{
		Addr: redisAddr,
	})

	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("Error closing Redis client: %v", err)
		}
	}()

	// Verifichiamo che Redis sia disponibile.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatalf("Manager %s cannot connect to Redis: %v", managerID, err)
	}

	// Creiamo lo storage Redis e il Manager.
	store := redisstore.NewStore(redisClient)
	tokenManager := manager.NewManager(store)

	address := net.JoinHostPort("", managerPort)

	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatalf("Manager %s failed to listen: %v", managerID, err)
	}
	defer listener.Close()

	// Creiamo il server gRPC associandolo al Manager.
	grpcServer := grpc.NewServer()

	server := manager.NewGRPCServer(tokenManager)
	tokenbucketpb.RegisterTokenBucketServiceServer(grpcServer, server)

	log.Printf(
		"Token Bucket Manager %s listening on port %s (Redis: %s)",
		managerID,
		managerPort,
		redisAddr,
	)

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
