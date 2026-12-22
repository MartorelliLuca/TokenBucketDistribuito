package main

import (
	"context"
	"fmt"
	"log"
	"time"

	tokenbucketpb "github.com/MartorelliLuca/TokenBucketDistribuito/api/proto"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/circuitbreaker"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/cluster"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/gateway"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

/* TODO: COMMENTA VARI FILE PER LOGICA APPLICATIVA CHIESTA IN FILE DI CONSEGNA.*/

const managerRPCTimeout = 2 * time.Second

type grpcTokenConsumer struct {
	client tokenBucketRPC
}

type tokenBucketRPC interface {
	ConsumeTokens(
		ctx context.Context,
		in *tokenbucketpb.ConsumeRequest,
		opts ...grpc.CallOption,
	) (*tokenbucketpb.ConsumeResponse, error)
}

func (c *grpcTokenConsumer) Consume(
	ctx context.Context,
	clientID string,
	cost int64,
) (gateway.ConsumeResult, error) {

	response, err := c.client.ConsumeTokens(ctx, &tokenbucketpb.ConsumeRequest{
		ClientId: clientID,
		Cost:     cost,
	})

	if err != nil {
		return gateway.ConsumeResult{}, err
	}

	return gateway.ConsumeResult{
		Allowed:         response.GetAllowed(),
		RemainingTokens: response.GetRemainingTokens(),
		RetryAfterMs:    response.GetRetryAfterMs(),
	}, nil
}

// ClusterTokenConsumer seleziona il Manager responsabile
// e inoltra la richiesta al relativo client gRPC.
type ClusterTokenConsumer struct {
	managers   []cluster.ManagerNode
	clients    map[string]*grpcTokenConsumer
	conns      []*grpc.ClientConn
	breakers   map[string]*circuitbreaker.CircuitBreaker
	rpcTimeout time.Duration
}

func NewClusterTokenConsumer(
	managers []cluster.ManagerNode,
) (*ClusterTokenConsumer, error) {

	if len(managers) == 0 {
		return nil, cluster.ErrNoManager
	}

	// Se la configurazione è errata, interrompi la costruzione prima di creare la connessione gRPC
	if _, err := cluster.SelectManager(managers, "validation-client"); err != nil {
		return nil, fmt.Errorf("invalid manager configuration: %w", err)
	}

	consumer := &ClusterTokenConsumer{
		managers:   managers,
		clients:    make(map[string]*grpcTokenConsumer),
		breakers:   make(map[string]*circuitbreaker.CircuitBreaker),
		rpcTimeout: managerRPCTimeout,
	}

	for _, manager := range managers {

		breaker, err := circuitbreaker.New(
			3,
			5*time.Second,
		)
		if err != nil {
			consumer.Close()
			return nil, fmt.Errorf(
				"creating circuit breaker for %s: %w",
				manager.ID,
				err,
			)
		}

		consumer.breakers[manager.ID] = breaker

		conn, err := grpc.NewClient(
			manager.Address,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			consumer.Close()
			return nil, fmt.Errorf(
				"creating connection to %s: %w",
				manager.ID,
				err,
			)
		}

		consumer.conns = append(consumer.conns, conn)

		consumer.clients[manager.ID] = &grpcTokenConsumer{
			client: tokenbucketpb.NewTokenBucketServiceClient(conn),
		}
	}

	return consumer, nil
}

// Consume seleziona il Manager e delega la richiesta.
func (c *ClusterTokenConsumer) Consume(
	ctx context.Context,
	clientID string,
	cost int64,
) (gateway.ConsumeResult, error) {

	// Seleziona il Manager responsabile del client
	manager, err := cluster.SelectManager(c.managers, clientID)
	if err != nil {
		return gateway.ConsumeResult{}, err
	}

	// Recupera il client gRPC del Manager
	client, exists := c.clients[manager.ID]
	if !exists {
		return gateway.ConsumeResult{}, fmt.Errorf(
			"no gRPC client configured for manager %s",
			manager.ID,
		)
	}

	// Recupera il Circuit Breaker del Manager
	breaker, exists := c.breakers[manager.ID]
	if !exists {
		return gateway.ConsumeResult{}, fmt.Errorf(
			"no circuit breaker configured for manager %s",
			manager.ID,
		)
	}

	log.Printf(
		"[CB] Selected manager=%s client=%s",
		manager.ID,
		clientID,
	)

	// Richiede il permesso al Circuit Breaker
	permit, err := breaker.Allow()
	if err != nil {
		log.Printf(
			"[CB] Request blocked: manager=%s client=%s error=%v",
			manager.ID,
			clientID,
			err,
		)
		return gateway.ConsumeResult{}, fmt.Errorf(
			"manager %s: %w",
			manager.ID,
			err,
		)
	}

	// Imposta un timeout per la comunicazione con il Manager.
	rpcCtx, cancel := context.WithTimeout(ctx, c.rpcTimeout)
	defer cancel()

	// Chiamata gRPC.
	result, err := client.Consume(rpcCtx, clientID, cost)

	// Gestisce il risultato della chiamata
	if err != nil {
		log.Printf(
			"[CB] RPC failed: manager=%s client=%s error=%v",
			manager.ID,
			clientID,
			err,
		)
		handleCircuitBreakerError(breaker, permit, err)

		return gateway.ConsumeResult{}, fmt.Errorf(
			"manager %s: %w",
			manager.ID,
			err,
		)
	} else {
		log.Printf(
			"[CB] RPC succeeded: manager=%s client=%s allowed=%v",
			manager.ID,
			clientID,
			result.Allowed,
		)
	}

	// Chiamata riuscita
	breaker.OnSuccess(permit)

	return result, nil
}

// Close chiude tutte le connessioni gRPC.
func (c *ClusterTokenConsumer) Close() {
	for _, conn := range c.conns {
		if conn != nil {
			_ = conn.Close()
		}
	}

	c.conns = nil
}

// Stabilisce se l'errore indica un problema di disponibilità del Manager.
func handleCircuitBreakerError(
	breaker *circuitbreaker.CircuitBreaker,
	permit *circuitbreaker.Permit,
	err error,
) {
	switch status.Code(err) {

	case codes.Canceled:
		breaker.OnAbandon(permit)

	case codes.Unavailable,
		codes.DeadlineExceeded,
		codes.Internal,
		codes.DataLoss,
		codes.Unknown,
		codes.ResourceExhausted:
		breaker.OnFailure(permit)

	default:
		// Errore applicativo o operazione non supportata:
		// il Manager ha risposto.
		breaker.OnSuccess(permit)
	}
}
