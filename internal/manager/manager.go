package manager

import (
	"errors"
	"sync"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
)

var (
	ErrInvalidClientID = errors.New("il client ID non può essere vuoto")
	ErrBucketExists    = errors.New("bucket già esistente per questo client")
	ErrBucketNotFound  = errors.New("bucket non trovato per questo client")
	ErrBucketDeleting  = errors.New("eliminazione del bucket in corso")
)

type managedBucket struct {
	bucket *tokenbucket.Bucket
	// Protegge l'utilizzo e il ciclo di vita del singolo bucket
	mu sync.RWMutex
}

type Manager struct {
	buckets  map[string]*managedBucket
	deleting map[string]struct{}
	// Protegge la mappa dei bucket e la mappa deleting
	mu sync.RWMutex
}

// Bucket.mu => Protegge i token, il refill e le operazioni interne al bucket

// Non riceviamo la mappa dall'esterno, per evitare che altri componenti
// possano modificarla senza utilizzare il Mutex del Manager.
func NewManager() *Manager {
	return &Manager{
		buckets:  make(map[string]*managedBucket),
		deleting: make(map[string]struct{}),
	}
}

// Crea un nuovo bucket per un client specifico. Restituisce un errore se il bucket esiste già o se i parametri non sono validi.
func (m *Manager) CreateBucket(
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

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.buckets[clientID]; exists {
		return ErrBucketExists
	}

	m.buckets[clientID] = &managedBucket{
		bucket: bucket,
	}

	return nil
}

// Restituisce il bucket per un client specifico, errore se il bucket non esiste.
func (m *Manager) getBucket(clientID string) (*managedBucket, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	bucket, exists := m.buckets[clientID]
	if !exists {
		return nil, ErrBucketNotFound
	}

	return bucket, nil
}

// Permette al Manager di recuperare il bucket del client e restituisce anche i token residui e il tempo di attesa.
func (m *Manager) Consume(
	clientID string,
	cost int64,
) (bool, int64, time.Duration, error) {

	m.mu.RLock()

	entry, exists := m.buckets[clientID]
	if !exists {
		m.mu.RUnlock()
		return false, 0, 0, ErrBucketNotFound
	}

	// Acquisiamo il lock del bucket mentre la mappa
	// è ancora protetta.
	entry.mu.RLock()

	// Ora possiamo rilasciare il lock della mappa:
	// il bucket non può essere cancellato mentre lo usiamo.
	m.mu.RUnlock()

	defer entry.mu.RUnlock()

	return entry.bucket.Consume(cost)
}

func (m *Manager) DeleteBucket(clientID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, exists := m.buckets[clientID]
	if !exists {
		return ErrBucketNotFound
	}

	// Attende che terminino gli eventuali Consume
	// già in corso su questo bucket.
	entry.mu.Lock()
	defer entry.mu.Unlock()

	delete(m.buckets, clientID)

	return nil
}

func (m *Manager) UpdateBucket(
	clientID string,
	capacity int64,
	refillAmount int64,
	refillPeriod time.Duration,
) error {

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, exists := m.buckets[clientID]
	if !exists {
		return ErrBucketNotFound
	}

	// Attende che terminino i consumi in corso.
	entry.mu.Lock()
	defer entry.mu.Unlock()

	return entry.bucket.Update(
		capacity,
		refillAmount,
		refillPeriod,
	)
}
