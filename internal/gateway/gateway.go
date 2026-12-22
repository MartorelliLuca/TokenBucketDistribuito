package gateway

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/messaging"
)

// ConsumeResult contiene il risultato della verifica dei token.
type ConsumeResult struct {
	Allowed         bool
	RemainingTokens int64
	RetryAfterMs    int64
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/users", g.usersHandler)
	mux.HandleFunc("/api/products", g.productsHandler)
	mux.HandleFunc("/api/orders", g.ordersHandler)

	return mux
}

// TokenConsumer definisce l'operazione richiesta al Manager.
// L'implementazione concreta utilizzerà il client gRPC.
type TokenConsumer interface {
	Consume(ctx context.Context, clientID string, cost int64) (ConsumeResult, error)
}

// EventPublisher definisce l'operazione necessaria
// per pubblicare eventi di esaurimento dei token.
type EventPublisher interface {
	PublishEvent(event messaging.Event) error
}

// Gateway rappresenta il componente HTTP che utilizza il Manager
// per autorizzare o rifiutare le richieste dei client.
type Gateway struct {
	tokenConsumer  TokenConsumer
	eventPublisher EventPublisher
}

// Crea una nuova istanza del Gateway.
func New(tokenConsumer TokenConsumer, publishers ...EventPublisher) *Gateway {
	gw := &Gateway{
		tokenConsumer: tokenConsumer,
	}

	if len(publishers) > 0 {
		gw.eventPublisher = publishers[0]
	}

	return gw
}

func (g *Gateway) authorize(
	w http.ResponseWriter,
	r *http.Request,
	cost int64,
) bool {
	// Recupera l'identificativo del client.
	clientID := r.Header.Get("X-Client-ID")

	if clientID == "" {
		http.Error(w, "Missing X-Client-ID header", http.StatusBadRequest)
		return false
	}

	// Misura il tempo necessario per completare l'autorizzazione.
	authorizationStart := time.Now()

	// Contatta il Manager per consumare i token.
	result, err := g.tokenConsumer.Consume(r.Context(), clientID, cost)

	authorizationLatency := time.Since(authorizationStart)

	// Comunica al client la durata dell'operazione.
	w.Header().Set(
		"X-Authorization-Latency-Ns",
		strconv.FormatInt(int64(authorizationLatency), 10),
	)

	if err != nil {
		log.Printf("Error contacting Token Bucket Manager: %v", err)
		http.Error(w, "Token service unavailable", http.StatusServiceUnavailable)
		return false
	}

	// Il client non dispone di token sufficienti.
	if !result.Allowed {
		// Pubblica un evento asincrono per il servizio Alerting.
		if g.eventPublisher != nil {
			event := messaging.Event{
				ClientID:  clientID,
				EventType: messaging.EventTypeTokenExhausted,
				Endpoint:  r.URL.Path,
				Cost:      cost,
				Timestamp: time.Now(),
			}

			if err := g.eventPublisher.PublishEvent(event); err != nil {
				log.Printf("Error publishing token exhaustion event: %v", err)
			}
		}

		if result.RetryAfterMs > 0 {
			retryAfterSeconds := (result.RetryAfterMs + 999) / 1000
			w.Header().Set("Retry-After", strconv.FormatInt(retryAfterSeconds, 10))
		}

		http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
		return false
	}

	return true
}

func (g *Gateway) usersHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// L'endpoint /api/users ha un costo di 1 token.
	if !g.authorize(w, r, 1) {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Users API",
	})
}

func (g *Gateway) productsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// L'endpoint /api/products ha un costo di 2 token.
	if !g.authorize(w, r, 2) {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Products API",
	})
}

func (g *Gateway) ordersHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// L'endpoint /api/orders ha un costo di 5 token.
	if !g.authorize(w, r, 5) {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Order received",
	})
}
