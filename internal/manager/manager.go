package manager

import (
	"context"
	"errors"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
)

var (
	ErrInvalidClientID = errors.New("il client ID non può essere vuoto")
	ErrBucketExists    = errors.New("bucket già esistente per questo client")
	ErrBucketNotFound  = errors.New("bucket non trovato per questo client")
	ErrBucketDeleting  = errors.New("eliminazione del bucket in corso")
)

type Manager struct {
	store BucketStore
}

func NewManager(store BucketStore) *Manager {
	return &Manager{
		store: store,
	}
}

// CreateBucket crea un nuovo bucket e ne salva lo stato iniziale.
func (m *Manager) CreateBucket(
	ctx context.Context,
	clientID string,
	capacity int64,
	refillAmount int64,
	refillPeriod time.Duration,
) error {
	if clientID == "" {
		return ErrInvalidClientID
	}

	bucket, err := tokenbucket.NewBucket(
		capacity,
		refillAmount,
		refillPeriod,
	)
	if err != nil {
		return err
	}

	return m.store.Create(
		ctx,
		clientID,
		bucket.Snapshot(),
	)
}

// Consume delega allo storage il consumo atomico dei token.
func (m *Manager) Consume(
	ctx context.Context,
	clientID string,
	cost int64,
) (bool, int64, time.Duration, error) {
	if clientID == "" {
		return false, 0, 0, ErrInvalidClientID
	}

	return m.store.Consume(ctx, clientID, cost)
}

// UpdateBucket modifica la configurazione del bucket.
func (m *Manager) UpdateBucket(
	ctx context.Context,
	clientID string,
	capacity int64,
	refillAmount int64,
	refillPeriod time.Duration,
) error {
	if clientID == "" {
		return ErrInvalidClientID
	}

	return m.store.Update(
		ctx,
		clientID,
		capacity,
		refillAmount,
		refillPeriod,
	)
}

// DeleteBucket elimina il bucket dallo storage.
func (m *Manager) DeleteBucket(
	ctx context.Context,
	clientID string,
) error {
	if clientID == "" {
		return ErrInvalidClientID
	}

	return m.store.Delete(ctx, clientID)
}
