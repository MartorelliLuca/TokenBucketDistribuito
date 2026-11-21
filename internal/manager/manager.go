package manager

import (
	"errors"
	"sync"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
)

type Manager struct {
	buckets map[string]*tokenbucket.Bucket
	mu      sync.Mutex
}

// Non riceviamo la mappa dall'esterno, per evitare che altri componenti
// possano modificarla senza utilizzare il Mutex del Manager.
// Questo comprometterebbe la sicurezza degli accessi concorrenti.
func NewManager() *Manager {
	return &Manager{
		buckets: make(map[string]*tokenbucket.Bucket),
	}
}

// Crea un nuovo bucket per un client specifico. Restituisce un errore se il bucket esiste già o se i parametri non sono validi.
func (m *Manager) CreateBucket(clientID string, capacity float64, refillRate float64) error {
	if clientID == "" {
		return errors.New("Il client ID non può essere vuoto")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.buckets[clientID]; exists {
		return errors.New("bucket esiste già per questo client")
	}

	bucket, err := tokenbucket.NewBucket(capacity, refillRate)
	if err != nil {
		return err
	}

	m.buckets[clientID] = bucket

	return nil
}

// Restituisce il bucket per un client specifico, errore se il bucket non esiste.
func (m *Manager) getBucket(clientID string) (*tokenbucket.Bucket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	bucket, exists := m.buckets[clientID]
	if !exists {
		return nil, errors.New("bucket non trovato per questo client")
	}

	return bucket, nil
}

// Permette al Manager di recuperare il bucket del client e restituisce anche i token residui e il tempo di attesa.
func (m *Manager) Consume(clientID string, cost float64) (bool, float64, time.Duration, error) {
	bucket, err := m.getBucket(clientID)
	if err != nil {
		return false, 0, 0, err
	}

	return bucket.Consume(cost)
}
