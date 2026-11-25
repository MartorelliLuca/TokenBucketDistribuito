package tokenbucket

import (
	"errors"
	"math"
	"sync"
	"time"
)

var (
	ErrInvalidCapacity   = errors.New("Deve essere specificata una capacità positiva")
	ErrInvalidRefillRate = errors.New("Il tasso di riempimento non può essere negativo")
	ErrInvalidCost       = errors.New("il costo deve essere maggiore di zero")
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
func NewBucket(capacity, refillRate float64) (*Bucket, error) {
	if capacity <= 0 || math.IsNaN(capacity) || math.IsInf(capacity, 0) {
		return nil, ErrInvalidCapacity
	}

	if refillRate < 0 || math.IsNaN(refillRate) || math.IsInf(refillRate, 0) {
		return nil, ErrInvalidRefillRate
	}

	now := time.Now()

	return &Bucket{
		Capacity:   capacity,
		Tokens:     capacity,
		RefillRate: refillRate,
		LastRefill: now,
	}, nil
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

// Update modifica capacità e refill rate del bucket.
// I token già presenti vengono mantenuti, ma non possono superare
// la nuova capacità.
func (b *Bucket) Update(capacity, refillRate float64) error {
	if capacity <= 0 || math.IsNaN(capacity) || math.IsInf(capacity, 0) {
		return ErrInvalidCapacity
	}

	if refillRate < 0 || math.IsNaN(refillRate) || math.IsInf(refillRate, 0) {
		return ErrInvalidRefillRate
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// TODO: LAZY Prima aggiorniamo i token usando i vecchi parametri.
	b.refill()

	b.Capacity = capacity
	b.RefillRate = refillRate

	// Se la nuova capacità è inferiore ai token attuali,
	// riportiamo i token al nuovo limite.
	if b.Tokens > capacity {
		b.Tokens = capacity
	}

	return nil
}

/* Consume verifica se una richiesta può essere soddisfatta, consuma i token necessari e
 * restituisce lo stato aggiornato del bucket e il tempo di attesa prima di un eventuale retry.
 */
func (b *Bucket) Consume(cost float64) (bool, float64, time.Duration, error) {
	if cost <= 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return false, 0, 0, ErrInvalidCost
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// TODO: LAZY Aggiorna i token in base al tempo trascorso.
	b.refill()

	// Caso 1: il costo supera la capacità massima.
	if cost > b.Capacity {
		return false, b.Tokens, -1, nil
	}

	// Caso 2: token sufficienti.
	if b.Tokens >= cost {
		b.Tokens -= cost
		return true, b.Tokens, 0, nil
	}

	// Caso 3: token insufficienti.
	if b.RefillRate == 0 {
		return false, b.Tokens, -1, nil
	}

	missingTokens := cost - b.Tokens

	waitSeconds := missingTokens / b.RefillRate

	retryAfter := time.Duration(
		math.Ceil(waitSeconds * float64(time.Second)),
	)

	return false, b.Tokens, retryAfter, nil
}

/*Ho fatto si che il mutex protegge tutta l'operazione:
1. Refill.
2. Controllo dei token.
3. Eventuale consumo.
4. Lettura dei token residui.
*/
