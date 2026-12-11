package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/cluster"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// main è il punto di ingresso della CLI.
// Legge il primo argomento come comando ("create" | "consume")
// e delega alla funzione corrispondente.
func main() {
	// os.Args[0] è il percorso del binario, os.Args[1] è il comando.
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "create":
		// Esempio: --client-id foo --capacity 10 --refill-rate 2
		if err := createBucket(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "consume":
		// Esempio: --client-id foo --cost 2
		if err := consumeTokens(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	default:
		printUsage()
		os.Exit(1)
	}
}

func createBucket(args []string) error {
	// 1. Parsa i flag della riga di comando.
	flags := flag.NewFlagSet("create", flag.ContinueOnError)

	clientID := flags.String("client-id", defaultClientID(), "Identificativo del client")
	capacity := flags.Int64("capacity", 5, "Capacità massima del bucket")
	refillAmount := flags.Int64("refill-amount", 0, "Token aggiunti a ogni intervallo")
	refillPeriod := flags.Duration("refill-period", 0, "Intervallo di refill (es. 30s, 1m)")

	if err := flags.Parse(args); err != nil {
		return err
	}

	//  2. Determina quale ManagerNode è responsabile per il clientID e apre una connessione gRPC a quel nodo.
	client, conn, manager, err := connectToManager(*clientID)
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 3.Creazione del Bucket.
	response, err := client.CreateBucket(ctx, &tokenbucketpb.CreateBucketRequest{
		ClientId:       *clientID,
		Capacity:       *capacity,
		RefillAmount:   *refillAmount,
		RefillPeriodNs: int64(*refillPeriod),
	})
	if err != nil {
		return fmt.Errorf("errore nella creazione del bucket: %w", err)
	}

	// 4. Stampa quale manager ha gestito la richiesta e se il bucket è stato effettivamente creato o già esistente.
	log.Printf("Manager responsabile: %s", manager.ID)
	log.Printf("Bucket creato: %t", response.GetCreated())

	return nil
}

// Consuma token dal bucket del client specificato.
func consumeTokens(args []string) error {
	// 1. Parsa i flag della CLI.
	flags := flag.NewFlagSet("consume", flag.ContinueOnError)

	clientID := flags.String("client-id", defaultClientID(), "Identificativo del client")
	cost := flags.Int64("cost", 1, "Costo della richiesta in token")

	if err := flags.Parse(args); err != nil {
		return err
	}

	// 2. Determina quale ManagerNode è responsabile per il clientID e apre una connessione gRPC a quel nodo.
	client, conn, manager, err := connectToManager(*clientID)
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 3. Invia la richiesta di consumo token al Manager responsabile.
	response, err := client.ConsumeTokens(ctx, &tokenbucketpb.ConsumeRequest{
		ClientId: *clientID,
		Cost:     *cost,
	})
	if err != nil {
		return fmt.Errorf("errore nel consumo dei token: %w", err)
	}

	log.Printf("Manager responsabile: %s", manager.ID)
	log.Printf("Richiesta consentita: %t", response.GetAllowed())
	log.Printf("Token residui: %d", response.GetRemainingTokens())
	log.Printf("Retry dopo: %d ms", response.GetRetryAfterMs())

	return nil
}

// Risolve il routing e stabilisce la connessione gRPC.
func connectToManager(clientID string) (
	tokenbucketpb.TokenBucketServiceClient,
	*grpc.ClientConn,
	cluster.ManagerNode,
	error,
) {
	// Carica la configurazione condivisa dei Manager.
	managers, err := cluster.LoadManagersFromEnv()
	if err != nil {
		return nil, nil, cluster.ManagerNode{},
			fmt.Errorf("errore nel caricamento dei Manager: %w", err)
	}

	// Seleziona il Manager responsabile del client.
	manager, err := cluster.SelectManager(managers, clientID)
	if err != nil {
		return nil, nil, cluster.ManagerNode{}, err
	}

	log.Printf(
		"Client %s assegnato a %s (%s)",
		clientID,
		manager.ID,
		manager.Address,
	)

	// Crea la connessione gRPC.
	conn, err := grpc.NewClient(
		manager.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, nil, cluster.ManagerNode{},
			fmt.Errorf("errore nella connessione al Manager: %w", err)
	}

	client := tokenbucketpb.NewTokenBucketServiceClient(conn)

	return client, conn, manager, nil
}

func defaultClientID() string {
	clientID := os.Getenv("CLIENT_ID")
	if clientID == "" {
		return "client-123"
	}
	return clientID
}

func printUsage() {
	fmt.Println(`Utilizzo:
	go run ./cmd/grpc-client create [opzioni]
	go run ./cmd/grpc-client consume [opzioni]

	Operazioni:

	create:
    --client-id       Identificativo del client
    --capacity        Capacità massima del bucket (default: 5)
    --refill-amount   Token aggiunti a ogni intervallo (default: 0)
    --refill-period   Intervallo di refill, ad esempio 1m (default: 0)

	consume:
		--client-id       Identificativo del client
		--cost            Costo della richiesta (default: 1)

	È possibile specificare CLIENT_ID anche tramite variabile d'ambiente.`)
}
