package tokenbucket

import (
	"errors"
	"math/big"
	"sync"
	"time"
)

var (
	ErrInvalidCapacity     = errors.New("capacity must be greater than zero")
	ErrInvalidRefillAmount = errors.New("refill amount cannot be negative")
	ErrInvalidRefillPeriod = errors.New("refill period cannot be negative and must be greater than zero when refill is enabled")
	ErrInvalidCost         = errors.New("cost must be greater than zero")
	ErrInvalidState        = errors.New("invalid bucket state")
)

const maxDuration = time.Duration(1<<63 - 1)

// State rappresenta lo stato persistibile di un bucket.
// RefillRemainder è una stringa decimale per conservare esattamente il valore del big.Int.
type State struct {
	Capacity         int64
	Tokens           int64
	RefillAmount     int64
	RefillPeriod     time.Duration
	LastRefillUnixNS int64
	RefillRemainder  string
}

// Bucket rappresenta un contenitore a secchiello per il controllo del tasso di richieste.
type Bucket struct {
	mu           sync.Mutex // Mutex per garantire l'accesso concorrente sicuro al bucket.
	Capacity     int64      // Capacità massima del bucket.
	Tokens       int64      // Numero di token attualmente presenti nel bucket.
	RefillAmount int64
	RefillPeriod time.Duration
	LastRefill   time.Time // L'ultima volta in cui il bucket è stato riempito.

	// Conserva il progresso temporale verso il prossimo token.
	// È un valore intero espresso in nanosecondi * token.
	refillRemainder big.Int
}

// Snapshot restituisce una copia coerente dello stato corrente.
func (b *Bucket) Snapshot() State {
	b.mu.Lock()
	defer b.mu.Unlock()

	return State{
		Capacity:         b.Capacity,
		Tokens:           b.Tokens,
		RefillAmount:     b.RefillAmount,
		RefillPeriod:     b.RefillPeriod,
		LastRefillUnixNS: b.LastRefill.UnixNano(),
		RefillRemainder:  b.refillRemainder.String(),
	}
}

// NewBucketFromState ricostruisce un bucket a partire
// da uno stato precedentemente persistito.
func NewBucketFromState(state State) (*Bucket, error) {
	if state.Capacity <= 0 {
		return nil, ErrInvalidState
	}

	if state.Tokens < 0 || state.Tokens > state.Capacity {
		return nil, ErrInvalidState
	}

	if state.RefillAmount < 0 {
		return nil, ErrInvalidState
	}

	if state.RefillPeriod < 0 ||
		(state.RefillAmount > 0 && state.RefillPeriod == 0) {
		return nil, ErrInvalidState
	}

	remainder := new(big.Int)

	if _, ok := remainder.SetString(state.RefillRemainder, 10); !ok {
		return nil, ErrInvalidState
	}

	if remainder.Sign() < 0 {
		return nil, ErrInvalidState
	}

	if state.RefillAmount == 0 {
		if remainder.Sign() != 0 {
			return nil, ErrInvalidState
		}
	} else {
		period := big.NewInt(int64(state.RefillPeriod))

		if remainder.Cmp(period) >= 0 {
			return nil, ErrInvalidState
		}
	}

	bucket := &Bucket{
		Capacity:     state.Capacity,
		Tokens:       state.Tokens,
		RefillAmount: state.RefillAmount,
		RefillPeriod: state.RefillPeriod,
		LastRefill:   time.Unix(0, state.LastRefillUnixNS),
	}

	bucket.refillRemainder.Set(remainder)

	return bucket, nil
}

// Crea un nuovo bucket con la capacità e il tasso di riempimento specificati.
// Restituisce un errore se i parametri non sono validi.
func NewBucket(
	capacity int64,
	refillAmount int64,
	refillPeriod time.Duration,
) (*Bucket, error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}
	if refillAmount < 0 {
		return nil, ErrInvalidRefillAmount
	}
	if refillAmount > 0 && refillPeriod <= 0 {
		return nil, ErrInvalidRefillPeriod
	}

	return &Bucket{
		Capacity:     capacity,
		Tokens:       capacity,
		RefillAmount: refillAmount,
		RefillPeriod: refillPeriod,
		LastRefill:   time.Now(),
	}, nil
}

// Riempie il bucket in base al tempo trascorso dall'ultimo riempimento.
func (b *Bucket) refill() {
	now := time.Now()

	// Se il bucket è pieno, il tempo accumulato non deve
	// produrre token aggiuntivi dopo una successiva richiesta.
	if b.Tokens >= b.Capacity {
		b.Tokens = b.Capacity
		b.refillRemainder.SetInt64(0)
		b.LastRefill = now
		return
	}

	if b.RefillAmount == 0 {
		b.LastRefill = now
		return
	}

	elapsed := now.Sub(b.LastRefill)
	if elapsed <= 0 {
		return
	}

	// progresso = nanosecondi trascorsi * token per intervallo
	//              + progresso temporale già accumulato.
	progress := new(big.Int).SetInt64(int64(elapsed))
	progress.Mul(progress, big.NewInt(b.RefillAmount))
	progress.Add(progress, &b.refillRemainder)

	periodNs := big.NewInt(int64(b.RefillPeriod))
	tokensToAdd := new(big.Int)
	remainder := new(big.Int)

	tokensToAdd.QuoRem(progress, periodNs, remainder)

	missing := b.Capacity - b.Tokens

	// Evito conversioni a int64 e overflow se il risultato del calcolo supera i token mancanti.
	if tokensToAdd.Cmp(big.NewInt(missing)) >= 0 {
		b.Tokens = b.Capacity
		b.refillRemainder.SetInt64(0)
	} else {
		b.Tokens += tokensToAdd.Int64()
		b.refillRemainder.Set(remainder)
	}

	b.LastRefill = now
}

// Update modifica capacità e refill rate del bucket.
// I token già presenti vengono mantenuti, ma non possono superare
// la nuova capacità.
func (b *Bucket) Update(capacity int64, refillAmount int64, refillPeriod time.Duration) error {
	if capacity <= 0 {
		return ErrInvalidCapacity
	}
	if refillAmount < 0 {
		return ErrInvalidRefillAmount
	}

	if refillPeriod < 0 || (refillAmount > 0 && refillPeriod == 0) {
		return ErrInvalidRefillPeriod
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// Prima aggiorniamo il bucket usando i vecchi parametri.
	b.refill()

	b.Capacity = capacity
	b.RefillAmount = refillAmount
	b.RefillPeriod = refillPeriod

	// Se la nuova capacità è inferiore ai token attuali,
	// riportiamo i token al nuovo limite.
	if b.Tokens > capacity {
		b.Tokens = capacity
	}

	// Il residuo è legato ai vecchi parametri di refill.
	// Non deve essere riutilizzato con la nuova configurazione.
	b.refillRemainder.SetInt64(0)
	b.LastRefill = time.Now()

	return nil
}

/* Consume verifica se una richiesta può essere soddisfatta, consuma i token necessari e
 * restituisce lo stato aggiornato del bucket e il tempo di attesa prima di un eventuale retry.
 */
func (b *Bucket) Consume(
	cost int64,
) (allowed bool, remaining int64, retryAfter time.Duration, err error) {
	if cost <= 0 {
		return false, 0, 0, ErrInvalidCost
	}

	b.mu.Lock()
	defer b.mu.Unlock()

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
	if b.RefillAmount == 0 {
		return false, b.Tokens, -1, nil
	}

	missing := cost - b.Tokens

	// Tempo necessario:
	// ceil((missing * periodo - progresso_residuo) / refillAmount)
	required := new(big.Int).Mul(
		big.NewInt(missing),
		big.NewInt(int64(b.RefillPeriod)),
	)
	required.Sub(required, &b.refillRemainder)

	divisor := big.NewInt(b.RefillAmount)
	quotient := new(big.Int)
	remainder := new(big.Int)
	quotient.QuoRem(required, divisor, remainder)

	if remainder.Sign() > 0 {
		quotient.Add(quotient, big.NewInt(1))
	}

	if !quotient.IsInt64() || quotient.Int64() > int64(maxDuration) {
		return false, b.Tokens, maxDuration, nil
	}

	return false, b.Tokens, time.Duration(quotient.Int64()), nil
}

/*Ho fatto si che il mutex protegge tutta l'operazione:
1. Refill.
2. Controllo dei token.
3. Eventuale consumo.
4. Lettura dei token residui.
*/
