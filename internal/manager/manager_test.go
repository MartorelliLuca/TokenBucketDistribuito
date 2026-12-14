package manager

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
)

// fakeBucketStore simula il repository utilizzato dal Manager.
// La sua implementazione è volutamente semplice: i test del package redis
// verificano separatamente il comportamento del backend Redis.
type fakeBucketStore struct {
	mu      sync.Mutex
	buckets map[string]*tokenbucket.Bucket
}

func newFakeBucketStore() *fakeBucketStore {
	return &fakeBucketStore{
		buckets: make(map[string]*tokenbucket.Bucket),
	}
}

func (s *fakeBucketStore) Create(
	ctx context.Context,
	clientID string,
	state tokenbucket.State,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	bucket, err := tokenbucket.NewBucketFromState(state)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.buckets[clientID]; exists {
		return ErrBucketExists
	}

	s.buckets[clientID] = bucket
	return nil
}

func (s *fakeBucketStore) Consume(
	ctx context.Context,
	clientID string,
	cost int64,
) (bool, int64, time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return false, 0, 0, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	bucket, exists := s.buckets[clientID]
	if !exists {
		return false, 0, 0, ErrBucketNotFound
	}

	return bucket.Consume(cost)
}

func (s *fakeBucketStore) Update(
	ctx context.Context,
	clientID string,
	capacity int64,
	refillAmount int64,
	refillPeriod time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	bucket, exists := s.buckets[clientID]
	if !exists {
		return ErrBucketNotFound
	}

	return bucket.Update(
		capacity,
		refillAmount,
		refillPeriod,
	)
}

func (s *fakeBucketStore) Delete(
	ctx context.Context,
	clientID string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.buckets[clientID]; !exists {
		return ErrBucketNotFound
	}

	delete(s.buckets, clientID)
	return nil
}

func newTestManager() *Manager {
	return NewManager(newFakeBucketStore())
}

func TestNewManager(t *testing.T) {
	m := newTestManager()

	if m == nil {
		t.Fatal("NewManager() ha restituito nil")
	}
}

func TestCreateBucket(t *testing.T) {
	m := newTestManager()

	err := m.CreateBucket(
		context.Background(),
		"client-1",
		10,
		2,
		time.Second,
	)
	if err != nil {
		t.Fatalf("CreateBucket() errore inatteso: %v", err)
	}

	// Verifichiamo che il bucket sia stato effettivamente creato
	// attraverso l'API pubblica Consume.
	allowed, remaining, _, err := m.Consume(
		context.Background(),
		"client-1",
		1,
	)
	if err != nil {
		t.Fatalf("Consume() errore inatteso: %v", err)
	}
	if !allowed {
		t.Fatal("il consumo avrebbe dovuto essere consentito")
	}
	if remaining != 9 {
		t.Errorf("attesi 9 token residui, ottenuti %d", remaining)
	}
}

func TestCreateBucketEmptyClientID(t *testing.T) {
	m := newTestManager()

	err := m.CreateBucket(
		context.Background(),
		"",
		10,
		2,
		time.Second,
	)

	if !errors.Is(err, ErrInvalidClientID) {
		t.Fatalf("atteso ErrInvalidClientID, ottenuto: %v", err)
	}
}

func TestCreateBucketDuplicate(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 2, time.Second); err != nil {
		t.Fatalf("prima creazione fallita: %v", err)
	}

	err := m.CreateBucket(ctx, "client-1", 20, 5, time.Second)

	if !errors.Is(err, ErrBucketExists) {
		t.Fatalf("atteso ErrBucketExists, ottenuto: %v", err)
	}
}

func TestCreateBucketInvalidCapacity(t *testing.T) {
	m := newTestManager()

	err := m.CreateBucket(
		context.Background(),
		"client-1",
		0,
		2,
		time.Second,
	)

	if !errors.Is(err, tokenbucket.ErrInvalidCapacity) {
		t.Fatalf("atteso ErrInvalidCapacity, ottenuto: %v", err)
	}
}

func TestCreateBucketInvalidRefillAmount(t *testing.T) {
	m := newTestManager()

	err := m.CreateBucket(
		context.Background(),
		"client-1",
		10,
		-1,
		time.Second,
	)

	if !errors.Is(err, tokenbucket.ErrInvalidRefillAmount) {
		t.Fatalf("atteso ErrInvalidRefillAmount, ottenuto: %v", err)
	}
}

func TestConsume(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	allowed, remaining, retryAfter, err := m.Consume(ctx, "client-1", 3)

	if err != nil {
		t.Fatalf("Consume() errore inatteso: %v", err)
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
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 5, 0, 0); err != nil {
		t.Fatal(err)
	}

	allowed, remaining, retryAfter, err := m.Consume(ctx, "client-1", 6)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}
	if allowed {
		t.Fatal("il consumo non avrebbe dovuto essere consentito")
	}
	if remaining != 5 {
		t.Errorf("attesi 5 token, ottenuti %d", remaining)
	}
	if retryAfter != -1 {
		t.Errorf("atteso retryAfter pari a -1, ottenuto %v", retryAfter)
	}
}

func TestConsumeBucketNotFound(t *testing.T) {
	m := newTestManager()

	allowed, remaining, retryAfter, err := m.Consume(
		context.Background(),
		"client-inesistente",
		1,
	)

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}
	if allowed || remaining != 0 || retryAfter != 0 {
		t.Errorf(
			"valori inattesi: allowed=%v remaining=%d retryAfter=%v",
			allowed,
			remaining,
			retryAfter,
		)
	}
}

func TestConsumeInvalidCost(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	_, _, _, err := m.Consume(ctx, "client-1", 0)

	if !errors.Is(err, tokenbucket.ErrInvalidCost) {
		t.Fatalf("atteso ErrInvalidCost, ottenuto: %v", err)
	}
}

func TestUpdateBucket(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.UpdateBucket(ctx, "client-1", 5, 0, 0)
	if err != nil {
		t.Fatalf("UpdateBucket() errore inatteso: %v", err)
	}

	allowed, remaining, retryAfter, err := m.Consume(ctx, "client-1", 6)

	if err != nil {
		t.Fatalf("Consume() errore inatteso: %v", err)
	}
	if allowed {
		t.Fatal("il consumo non avrebbe dovuto essere consentito")
	}
	if remaining != 5 {
		t.Errorf("attesi 5 token residui, ottenuti %d", remaining)
	}
	if retryAfter != -1 {
		t.Errorf("atteso retryAfter pari a -1, ottenuto %v", retryAfter)
	}
}

func TestUpdateBucketNotFound(t *testing.T) {
	m := newTestManager()

	err := m.UpdateBucket(
		context.Background(),
		"client-inesistente",
		10,
		1,
		time.Second,
	)

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}

func TestUpdateBucketInvalidCapacity(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.UpdateBucket(ctx, "client-1", 0, 1, time.Second)

	if !errors.Is(err, tokenbucket.ErrInvalidCapacity) {
		t.Fatalf("atteso ErrInvalidCapacity, ottenuto: %v", err)
	}
}

func TestUpdateBucketInvalidRefillAmount(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	err := m.UpdateBucket(ctx, "client-1", 10, -1, time.Second)

	if !errors.Is(err, tokenbucket.ErrInvalidRefillAmount) {
		t.Fatalf("atteso ErrInvalidRefillAmount, ottenuto: %v", err)
	}
}

func TestDeleteBucket(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 10, 0, 0); err != nil {
		t.Fatal(err)
	}

	if err := m.DeleteBucket(ctx, "client-1"); err != nil {
		t.Fatalf("DeleteBucket() errore inatteso: %v", err)
	}

	_, _, _, err := m.Consume(ctx, "client-1", 1)

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound dopo DeleteBucket(), ottenuto: %v", err)
	}
}

func TestDeleteBucketNotFound(t *testing.T) {
	m := newTestManager()

	err := m.DeleteBucket(context.Background(), "client-inesistente")

	if !errors.Is(err, ErrBucketNotFound) {
		t.Fatalf("atteso ErrBucketNotFound, ottenuto: %v", err)
	}
}

func TestConcurrentConsume(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	const (
		capacity = 100
		workers  = 200
	)

	if err := m.CreateBucket(ctx, "client-1", capacity, 0, 0); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	allowedCount := 0

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			allowed, _, _, err := m.Consume(ctx, "client-1", 1)
			if err != nil {
				t.Errorf("Consume() errore: %v", err)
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

	_, remaining, _, err := m.Consume(ctx, "client-1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Errorf("attesi 0 token residui, ottenuti %d", remaining)
	}
}

func TestConcurrentConsumeAndDelete(t *testing.T) {
	m := newTestManager()
	ctx := context.Background()

	if err := m.CreateBucket(ctx, "client-1", 1000, 0, 0); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, _, _, err := m.Consume(ctx, "client-1", 1)

			if err != nil && !errors.Is(err, ErrBucketNotFound) {
				t.Errorf("errore inatteso durante Consume(): %v", err)
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()

		err := m.DeleteBucket(ctx, "client-1")
		if err != nil && !errors.Is(err, ErrBucketNotFound) {
			t.Errorf("errore inatteso durante DeleteBucket(): %v", err)
		}
	}()

	wg.Wait()

	_, _, _, err := m.Consume(ctx, "client-1", 1)
	if !errors.Is(err, ErrBucketNotFound) {
		t.Errorf("atteso ErrBucketNotFound dopo DeleteBucket(), ottenuto: %v", err)
	}
}
