package tokenbucket

import (
	"testing"
	"time"
)

// Testa la creazione di un nuovo bucket con parametri validi.
func TestNewBucket(t *testing.T) {
	bucket, err := NewBucket(10, 2)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if bucket.Capacity != 10 {
		t.Errorf("expected capacity 10, got %f", bucket.Capacity)
	}

	if bucket.Tokens != 10 {
		t.Errorf("expected 10 tokens, got %f", bucket.Tokens)
	}

	if bucket.RefillRate != 2 {
		t.Errorf("expected refill rate 2, got %f", bucket.RefillRate)
	}

	if bucket.LastRefill.IsZero() {
		t.Error("expected LastRefill to be initialized")
	}
}

// Testa la creazione di un bucket con capacità non valida.
func TestNewBucketInvalidCapacity(t *testing.T) {
	_, err := NewBucket(0, 2)

	if err == nil {
		t.Error("expected an error for zero capacity")
	}

	_, err = NewBucket(-5, 2)

	if err == nil {
		t.Error("expected an error for negative capacity")
	}
}

// Testa la creazione di un bucket con tasso di riempimento negativo.
func TestNewBucketNegativeRefillRate(t *testing.T) {
	_, err := NewBucket(10, -1)

	if err == nil {
		t.Error("expected an error for negative refill rate")
	}
}

// Testa la creazione di un bucket con tasso di riempimento zero.
func TestNewBucketZeroRefillRate(t *testing.T) {
	bucket, err := NewBucket(10, 0)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if bucket.RefillRate != 0 {
		t.Errorf("expected refill rate 0, got %f", bucket.RefillRate)
	}
}

func TestAllowSuccessfulRequest(t *testing.T) {
	bucket, _ := NewBucket(10, 0)

	allowed, err := bucket.Allow(3)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !allowed {
		t.Error("expected request to be allowed")
	}

	if bucket.Tokens != 7 {
		t.Errorf("expected 7 tokens, got %f", bucket.Tokens)
	}
}

func TestAllowInsufficientTokens(t *testing.T) {
	bucket, _ := NewBucket(10, 0)

	allowed, err := bucket.Allow(12)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if allowed {
		t.Error("expected request to be rejected")
	}

	if bucket.Tokens != 10 {
		t.Errorf("expected 10 tokens, got %f", bucket.Tokens)
	}
}

func TestAllowInvalidCost(t *testing.T) {
	bucket, _ := NewBucket(10, 0)

	_, err := bucket.Allow(0)

	if err == nil {
		t.Error("expected an error for zero cost")
	}

	_, err = bucket.Allow(-1)

	if err == nil {
		t.Error("expected an error for negative cost")
	}
}

func TestRefill(t *testing.T) {
	bucket, _ := NewBucket(10, 2)

	bucket.Tokens = 2
	bucket.LastRefill = time.Now().Add(-2 * time.Second)

	bucket.refill()

	// Dopo circa 2 secondi devono esserci circa 6 token.
	if bucket.Tokens < 5.9 || bucket.Tokens > 6.1 {
		t.Errorf("expected approximately 6 tokens, got %f", bucket.Tokens)
	}
}
