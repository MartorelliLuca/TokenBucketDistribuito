package tokenbucket

import (
	"errors"
	"math"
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

/* Consume verifica se una richiesta può essere soddisfatta, consuma i token necessari e
 * restituisce lo stato aggiornato del bucket e il tempo di attesa prima di un eventuale retry.
 */
func (b *Bucket) Consume(cost float64) (bool, float64, time.Duration, error) {
	if cost <= 0 {
		return false, 0, 0, errors.New("il costo deve essere maggiore di zero")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	//TODO: refill lazy (poi vedo se metterlo periodico)
	b.refill()

	// Una richiesta più costosa della capacità non potrà mai essere soddisfatta.
	if cost > b.Capacity {
		return false, b.Tokens, -1, nil
	}

	// Se i token disponibili sono insufficienti, calcola il tempo
	// di attesa necessario per ottenere i token mancanti.
	// (Verifica se crea troppa latenza e quindi meglio togliere il mutex da quessta operazione)
	if b.Tokens < cost {
		if b.RefillRate == 0 {
			return false, b.Tokens, -1, nil
		}

		missingTokens := cost - b.Tokens
		waitSeconds := missingTokens / b.RefillRate

		retryAfter := time.Duration(math.Ceil(
			waitSeconds * float64(time.Second),
		))

		return false, b.Tokens, retryAfter, nil
	}

	b.Tokens -= cost

	return true, b.Tokens, 0, nil
}

/*Ho fatto si che il mutex protegge tutta l'operazione:
1. Refill.
2. Controllo dei token.
3. Eventuale consumo.
4. Lettura dei token residui.
*/
