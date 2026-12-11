package manager

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
)

func TestNewManager(t *testing.T) {
	m := NewManager()

	if m == nil {
		t.Fatal("NewManager() ha restituito nil")
	}

	if m.buckets == nil {
		t.Fatal("la mappa buckets non è stata inizializzata")
	}

	if m.deleting == nil {
		t.Fatal("la mappa deleting non è stata inizializzata")
	}

	if len(m.buckets) != 0 {
		t.Fatalf("attesi 0 bucket, ottenuti %d", len(m.buckets))
	}
}

func TestCreateBucket(t *testing.T) {
	m := NewManager()

	err := m.CreateBucket("client-1", 10, 2, time.Second)
	if err != nil {
		t.Fatalf("CreateBucket() ha restituito un errore inatteso: %v", err)
	}

	entry, err := m.getBucket("client-1")
	if err != nil {
		t.Fatalf("getBucket() ha restituito un errore inatteso: %v", err)
	}

	if entry.bucket == nil {
		t.Fatal("il bucket creato è nil")
	}
}

func TestCreateBucketEmptyClientID(t *testing.T) {
	m := NewManager()

	err := m.CreateBucket("", 10, 2, time.Second)

	if !errors.Is(err, ErrInvalidClientID) {
		t.Fatalf("atteso ErrInvalidClientID, ottenuto: %v", err)
	}
}

func TestCreateBucketDuplicate(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 2, time.Second); err != nil {
		t.Fatalf("prima creazione fallita: %v", err)
	}

	err := m.CreateBucket("client-1", 20, 5, time.Second)

	if !errors.Is(err, ErrBucketExists) {
		t.Fatalf("atteso ErrBucketExists, ottenuto: %v", err)
	}
}

func TestCreateBucketInvalidCapacity(t *testing.T) {
	m := NewManager()

	err := m.CreateBucket("client-1", 0, 2, time.Second)

	if !errors.Is(err, tokenbucket.ErrInvalidCapacity) {
		t.Fatalf("atteso ErrInvalidCapacity, ottenuto: %v", err)
	}
}

func TestCreateBucketInvalidRefillRate(t *testing.T) {
	m := NewManager()

	err := m.CreateBucket("client-1", 10, -1, time.Second)

	if !errors.Is(err, tokenbucket.ErrInvalidRefillAmount) {
		t.Fatalf("atteso ErrInvalidRefillAmount, ottenuto: %v", err)
	}
}

func TestGetBucketNotFound(t *testing.T) {
	m := NewManager()

	_, err := m.getBucket("client-inesistente")

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}

func TestConsume(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	allowed, remaining, retryAfter, err := m.Consume("client-1", 3)

	if err != nil {
		t.Fatalf("Consume() ha restituito un errore inatteso: %v", err)
	}

	if !allowed {
		t.Fatal("il consumo avrebbe dovuto essere consentito")
	}

	if remaining != 7 {
		t.Errorf("attesi 7 token residui, ottenuti %d", remaining)
	}

	if retryAfter != 0 {
		t.Errorf("atteso retryAfter pari a 0, ottenuto %v", retryAfter)
	}
}

func TestConsumeInsufficientTokens(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 5, 0, 0); err != nil {
		t.Fatal(err)
	}

	allowed, remaining, retryAfter, err := m.Consume("client-1", 6)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}

	if allowed {
		t.Fatal("il consumo non avrebbe dovuto essere consentito")
	}

	if remaining != 5 {
		t.Errorf("i token non dovrebbero essere consumati: attesi 5, ottenuti %d", remaining)
	}

	if retryAfter != -1 {
		t.Errorf("atteso retryAfter pari a -1, ottenuto %v", retryAfter)
	}
}

func TestConsumeBucketNotFound(t *testing.T) {
	m := NewManager()

	allowed, remaining, retryAfter, err := m.Consume("client-inesistente", 1)

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}

	if allowed || remaining != 0 || retryAfter != 0 {
		t.Errorf("valori inattesi: allowed=%v remaining=%d retryAfter=%v",
			allowed, remaining, retryAfter)
	}
}

func TestConsumeInvalidCost(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	_, _, _, err := m.Consume("client-1", 0)

	if !errors.Is(err, tokenbucket.ErrInvalidCost) {
		t.Fatalf("atteso ErrInvalidCost, ottenuto: %v", err)
	}
}

func TestUpdateBucket(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.UpdateBucket("client-1", 5, 0, 0)
	if err != nil {
		t.Fatalf("UpdateBucket() ha restituito un errore inatteso: %v", err)
	}

	// La nuova capacità è 5: un costo di 6 non può essere soddisfatto.
	allowed, remaining, retryAfter, err := m.Consume("client-1", 6)

	if err != nil {
		t.Fatalf("errore inatteso durante Consume(): %v", err)
	}

	if allowed {
		t.Fatal("il consumo non avrebbe dovuto essere consentito")
	}

	if remaining != 5 {
		t.Errorf("attesi 5 token residui dopo l'aggiornamento, ottenuti %d", remaining)
	}

	if retryAfter != -1 {
		t.Errorf("atteso retryAfter pari a -1, ottenuto %v", retryAfter)
	}
}

func TestUpdateBucketNotFound(t *testing.T) {
	m := NewManager()

	err := m.UpdateBucket("client-inesistente", 10, 1, time.Second)

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}

func TestUpdateBucketInvalidCapacity(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.UpdateBucket("client-1", 0, 1, time.Second)

	if !errors.Is(err, tokenbucket.ErrInvalidCapacity) {
		t.Fatalf("atteso ErrInvalidCapacity, ottenuto: %v", err)
	}
}

func TestUpdateBucketInvalidRefillRate(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.UpdateBucket("client-1", 10, -1, time.Second)

	if !errors.Is(err, tokenbucket.ErrInvalidRefillAmount) {
		t.Fatalf("atteso ErrInvalidRefillAmount, ottenuto: %v", err)
	}
}

func TestDeleteBucket(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.DeleteBucket("client-1")
	if err != nil {
		t.Fatalf("DeleteBucket() ha restituito un errore inatteso: %v", err)
	}

	_, err = m.getBucket("client-1")

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("dopo l'eliminazione atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}

func TestDeleteBucketNotFound(t *testing.T) {
	m := NewManager()

	err := m.DeleteBucket("client-inesistente")

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}

func TestConcurrentConsume(t *testing.T) {
	m := NewManager()

	const (
		capacity = 100
		workers  = 200
	)

	if err := m.CreateBucket("client-1", capacity, 0, 0); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	allowedCount := 0

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			allowed, _, _, err := m.Consume("client-1", 1)
			if err != nil {
				t.Errorf("Consume() ha restituito un errore: %v", err)
				return
			}

			if allowed {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if allowedCount != capacity {
		t.Errorf("attesi %d consumi consentiti, ottenuti %d", capacity, allowedCount)
	}

	entry, err := m.getBucket("client-1")
	if err != nil {
		t.Fatal(err)
	}

	entry.mu.RLock()
	remaining := entry.bucket.Tokens
	entry.mu.RUnlock()

	if remaining != 0 {
		t.Errorf("attesi 0 token residui, ottenuti %d", remaining)
	}
}

func TestConcurrentConsumeAndDelete(t *testing.T) {
	m := NewManager()

	if err := m.CreateBucket("client-1", 1000, 0, 0); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	// Avvia più consumi concorrenti.
	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, _, _, err := m.Consume("client-1", 1)

			// La cancellazione può avvenire prima che il consumo
			// trovi il bucket: in quel caso NotFound è legittimo.
			if err != nil && !errors.Is(err, ErrBucketNotFound) {
				t.Errorf("errore inatteso durante Consume(): %v", err)
			}
		}()
	}

	// Avvia anche l'eliminazione.
	wg.Add(1)
	go func() {
		defer wg.Done()

		err := m.DeleteBucket("client-1")
		if err != nil && !errors.Is(err, ErrBucketNotFound) {
			t.Errorf("errore inatteso durante DeleteBucket(): %v", err)
		}
	}()

	wg.Wait()

	_, err := m.getBucket("client-1")
	if !errors.Is(err, ErrBucketNotFound) {
		t.Errorf("dopo DeleteBucket() atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}
