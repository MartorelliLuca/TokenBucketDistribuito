package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/circuitbreaker"
)

type fakeTokenConsumer struct {
	result   ConsumeResult
	err      error
	called   bool
	clientID string
	cost     float64
}

func (f *fakeTokenConsumer) Consume(
	ctx context.Context,
	clientID string,
	cost float64,
) (ConsumeResult, error) {
	f.called = true
	f.clientID = clientID
	f.cost = cost

	return f.result, f.err
}

func TestUsersHandlerAllowed(t *testing.T) {
	consumer := &fakeTokenConsumer{
		result: ConsumeResult{
			Allowed:         true,
			RemainingTokens: 9,
		},
	}

	gateway := New(consumer)

	req := httptest.NewRequest("GET", "/api/users", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d",
			http.StatusOK, rec.Code)
	}

	if !consumer.called {
		t.Fatal("expected TokenConsumer to be called")
	}

	if consumer.clientID != "client-123" {
		t.Errorf("expected clientID client-123, got %s",
			consumer.clientID)
	}

	if consumer.cost != 1 {
		t.Errorf("expected cost 1, got %f", consumer.cost)
	}
}

func TestUsersHandlerInsufficientTokens(t *testing.T) {
	consumer := &fakeTokenConsumer{
		result: ConsumeResult{
			Allowed:         false,
			RemainingTokens: 0.5,
			RetryAfterMs:    1500,
		},
	}

	gateway := New(consumer)

	req := httptest.NewRequest("GET", "/api/users", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status %d, got %d",
			http.StatusTooManyRequests, rec.Code)
	}

	if retryAfter := rec.Header().Get("Retry-After"); retryAfter != "2" {
		t.Errorf("expected Retry-After 2, got %s", retryAfter)
	}

	if !consumer.called {
		t.Fatal("expected TokenConsumer to be called")
	}
}

func TestUsersHandlerMissingClientID(t *testing.T) {
	consumer := &fakeTokenConsumer{}

	gateway := New(consumer)

	req := httptest.NewRequest("GET", "/api/users", nil)
	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d",
			http.StatusBadRequest, rec.Code)
	}

	if consumer.called {
		t.Error("TokenConsumer should not be called")
	}
}

func TestUsersHandlerManagerError(t *testing.T) {
	consumer := &fakeTokenConsumer{
		err: errors.New("manager unavailable"),
	}

	gateway := New(consumer)

	req := httptest.NewRequest("GET", "/api/users", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d",
			http.StatusServiceUnavailable, rec.Code)
	}

	if !consumer.called {
		t.Fatal("expected TokenConsumer to be called")
	}
}

func TestUsersHandlerInvalidMethod(t *testing.T) {
	consumer := &fakeTokenConsumer{}

	gateway := New(consumer)

	req := httptest.NewRequest("POST", "/api/users", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d",
			http.StatusMethodNotAllowed, rec.Code)
	}

	if consumer.called {
		t.Error("TokenConsumer should not be called")
	}
}

func TestUsersHandlerCircuitBreakerOpen(t *testing.T) {
	consumer := &fakeTokenConsumer{
		err: circuitbreaker.ErrCircuitOpen,
	}

	gateway := New(consumer)

	req := httptest.NewRequest("GET", "/api/users", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusServiceUnavailable,
			rec.Code,
		)
	}

	if !consumer.called {
		t.Fatal("expected TokenConsumer to be called")
	}
}

func TestProductsHandlerAllowed(t *testing.T) {
	consumer := &fakeTokenConsumer{
		result: ConsumeResult{
			Allowed:         true,
			RemainingTokens: 8,
		},
	}

	gateway := New(consumer)

	req := httptest.NewRequest("GET", "/api/products", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d",
			http.StatusOK, rec.Code)
	}

	if !consumer.called {
		t.Fatal("expected TokenConsumer to be called")
	}

	if consumer.cost != 2 {
		t.Errorf("expected cost 2, got %f", consumer.cost)
	}
}

func TestOrdersHandlerAllowed(t *testing.T) {
	consumer := &fakeTokenConsumer{
		result: ConsumeResult{
			Allowed:         true,
			RemainingTokens: 5,
		},
	}

	gateway := New(consumer)

	req := httptest.NewRequest("POST", "/api/orders", nil)
	req.Header.Set("X-Client-ID", "client-123")

	rec := httptest.NewRecorder()

	gateway.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d",
			http.StatusOK, rec.Code)
	}

	if !consumer.called {
		t.Fatal("expected TokenConsumer to be called")
	}

	if consumer.cost != 5 {
		t.Errorf("expected cost 5, got %f", consumer.cost)
	}
}
