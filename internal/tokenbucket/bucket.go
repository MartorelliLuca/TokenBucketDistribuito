package tokenbucket

import (
	"errors"
	"sync"
	"time"
)

// Bucket rappresenta un contenitore a secchiello per il controllo del tasso di richieste.
type Bucket struct {
	mu         sync.Mutex // Mutex per garantire l'accesso concorrente sicuro al bucket.
	Capacity   float64    // Capacità massima del bucket.
	Tokens     float64    // Numero di token attualmente presenti nel bucket.
	RefillRate float64    // Tasso di riempimento (token per secondo).
	LastRefill time.Time  // L'ultima volta in cui il bucket è stato riempito.
}

// Crea un nuovo bucket con la capacità e il tasso di riempimento specificati.
// Restituisce un errore se i parametri non sono validi.
func NewBucket(capacity float64, refillRate float64) (*Bucket, error) {
	if capacity <= 0 {
		return nil, errors.New("deve essere specificata una capacità positiva")
	}

	if refillRate < 0 {
		return nil, errors.New("il tasso di riempimento non può essere negativo")
	}

	bucket := &Bucket{
		Capacity:   capacity,
		Tokens:     capacity, // all'inizio il bucket è pieno
		RefillRate: refillRate,
		LastRefill: time.Now(),
	}

	return bucket, nil
}

// Riempie il bucket in base al tempo trascorso dall'ultimo riempimento.
func (b *Bucket) refill() {
	now := time.Now()

	elapsed := now.Sub(b.LastRefill).Seconds()

	// Tokens = min(Capacity, Tokens + dt * RefillRate)
	if elapsed > 0 {

		newTokens := elapsed * b.RefillRate

		b.Tokens += newTokens

		if b.Tokens > b.Capacity {
			b.Tokens = b.Capacity
		}

		b.LastRefill = now
	}
}

// Verifica se una richiesta con il costo specificato può essere consentita.
// Se i token disponibili sono sufficienti, li sottrae e restituisce true.
func (b *Bucket) Allow(cost float64) (bool, error) {
	if cost <= 0 {
		return false, errors.New("il costo deve essere maggiore di zero")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	//refill lazy (poi vedo se metterlo periodico)
	b.refill()

	if b.Tokens < cost {
		return false, nil
	}

	b.Tokens -= cost

	return true, nil
}
