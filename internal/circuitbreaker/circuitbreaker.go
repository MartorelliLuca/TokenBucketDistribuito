package circuitbreaker

import (
	"errors"
	"log"
	"sync"
	"time"
)

var (
	ErrCircuitOpen      = errors.New("circuit breaker is open")
	ErrInvalidThreshold = errors.New("failure threshold must be positive")
	ErrInvalidTimeout   = errors.New("open timeout must be positive")
)

type State int

const (
	Closed   State = 0
	Open     State = 1
	HalfOpen State = 2
)

type Permit struct {
	generation uint64 // identificatore della generazione corrente del Circuit Breaker
	probe      bool   // indica se il permesso è stato rilasciato per una richiesta di verifica nello stato Half-Open
}

type CircuitBreaker struct {
	mu sync.Mutex // Protegge l'accesso concorrente ai campi

	state            State
	failureCount     int
	failureThreshold int           // Soglia che provoca l'apertura
	openTimeout      time.Duration // Tempo minimo di permanenza in Open
	openedAt         time.Time     // Istante in cui il circuito è diventato Open

	generation    uint64 // Identifica il ciclo corrente
	probeInFlight bool   // Indica se la probe è già in esecuzione
}

func New(failureThreshold int, openTimeout time.Duration) (*CircuitBreaker, error) {
	if failureThreshold <= 0 {
		return nil, ErrInvalidThreshold
	}

	if openTimeout <= 0 {
		return nil, ErrInvalidTimeout
	}

	return &CircuitBreaker{
		state:            Closed,
		failureThreshold: failureThreshold,
		openTimeout:      openTimeout,
	}, nil
}

// Allow verifica se una richiesta può essere inoltrata.
// Se viene autorizzata, restituisce un Permit da usare al termine della richiesta.
func (cb *CircuitBreaker) Allow() (*Permit, error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	log.Printf(
		"[CB] Allow called: state=%v failures=%d generation=%d",
		cb.state,
		cb.failureCount,
		cb.generation,
	)

	switch cb.state {
	case Closed:
		return &Permit{
			generation: cb.generation,
		}, nil

	case Open:
		if time.Since(cb.openedAt) < cb.openTimeout {
			log.Printf("[CB] Circuit is OPEN: rejecting request")
			return nil, ErrCircuitOpen
		}

		cb.state = HalfOpen
		cb.probeInFlight = true

		return &Permit{
			generation: cb.generation,
			probe:      true,
		}, nil

	case HalfOpen:
		log.Printf("[CB] Circuit is HALF-OPEN: probe already in flight")
		return nil, ErrCircuitOpen

	default:
		return nil, ErrCircuitOpen
	}
}

// OnSuccess registra il successo di una richiesta autorizzata.
func (cb *CircuitBreaker) OnSuccess(permit *Permit) {
	if permit == nil {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	log.Printf(
		"[CB] OnSuccess: state=%v failures=%d probe=%v generation=%d",
		cb.state,
		cb.failureCount,
		permit.probe,
		cb.generation,
	)

	// Ignora risultati appartenenti a un ciclo precedente.
	if permit.generation != cb.generation {
		return
	}

	if permit.probe {
		if cb.state != HalfOpen || !cb.probeInFlight {
			return
		}

		cb.state = Closed
		cb.failureCount = 0
		cb.probeInFlight = false
		cb.generation++
		return
	}

	if cb.state == Closed {
		cb.failureCount = 0
	}
}

// OnFailure registra il fallimento di una richiesta autorizzata.
func (cb *CircuitBreaker) OnFailure(permit *Permit) {
	if permit == nil {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	log.Printf(
		"[CB] OnFailure: state=%v failures=%d threshold=%d probe=%v generation=%d",
		cb.state,
		cb.failureCount,
		cb.failureThreshold,
		permit.probe,
		cb.generation,
	)

	// Ignora risultati appartenenti a un ciclo precedente.
	if permit.generation != cb.generation {
		return
	}

	if permit.probe {
		if cb.state == HalfOpen && cb.probeInFlight {
			cb.open()
		}
		return
	}

	if cb.state != Closed {
		return
	}

	cb.failureCount++

	log.Printf(
		"[CB] Failure registered: failures=%d threshold=%d",
		cb.failureCount,
		cb.failureThreshold,
	)

	if cb.failureCount >= cb.failureThreshold {
		cb.open()
	}
}

func (cb *CircuitBreaker) open() {
	log.Printf(
		"[CB] OPENING circuit: failures=%d threshold=%d",
		cb.failureCount,
		cb.failureThreshold,
	)
	cb.state = Open
	cb.openedAt = time.Now()
	cb.probeInFlight = false
	cb.generation++
}

// State restituisce lo stato corrente del Circuit Breaker.
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	return cb.state
}

// Gestisce una richiesta autorizzata ma annullata prima di ottenere un risultato utile.
func (cb *CircuitBreaker) OnAbandon(permit *Permit) {
	if permit == nil {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if permit.generation != cb.generation {
		return
	}

	if permit.probe &&
		cb.state == HalfOpen &&
		cb.probeInFlight {
		cb.open()
	}
}
