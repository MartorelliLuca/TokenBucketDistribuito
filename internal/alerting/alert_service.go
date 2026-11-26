package alerting

import (
	"errors"
	"sync"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/messaging"
)

var (
	ErrInvalidThreshold = errors.New("la soglia deve essere positiva")
	ErrInvalidWindow    = errors.New("la finestra temporale deve essere positiva")
	ErrInvalidCooldown  = errors.New("il cooldown non può essere negativo")
	ErrInvalidClientID  = errors.New("il client ID non può essere vuoto")
)

// ClientStats contiene le statistiche relative a un singolo client.
type ClientStats struct {
	RejectedRequests []time.Time
	LastAlert        time.Time
}

// AlertService analizza gli eventi di richieste rifiutate.
type AlertService struct {
	mu      sync.Mutex
	clients map[string]*ClientStats

	threshold int
	window    time.Duration
	cooldown  time.Duration
}

// NewAlertService crea un nuovo Alert Service.
func NewAlertService(
	threshold int,
	window time.Duration,
	cooldown time.Duration,
) (*AlertService, error) {
	if threshold <= 0 {
		return nil, ErrInvalidThreshold
	}

	if window <= 0 {
		return nil, ErrInvalidWindow
	}

	if cooldown < 0 {
		return nil, ErrInvalidCooldown
	}

	return &AlertService{
		clients:   make(map[string]*ClientStats),
		threshold: threshold,
		window:    window,
		cooldown:  cooldown,
	}, nil
}

// ProcessEvent aggiorna le statistiche del client.
// Restituisce true quando deve essere generato un nuovo alert.
func (s *AlertService) ProcessEvent(event messaging.Event) (bool, error) {
	if event.ClientID == "" {
		return false, ErrInvalidClientID
	}

	if event.EventType != messaging.EventTypeTokenExhausted {
		return false, nil
	}

	now := time.Now()
	cutoff := now.Add(-s.window)

	s.mu.Lock()
	defer s.mu.Unlock()

	stats, exists := s.clients[event.ClientID]
	if !exists {
		stats = &ClientStats{}
		s.clients[event.ClientID] = stats
	}

	// Rimuove i rifiuti più vecchi della finestra temporale.
	recentRequests := stats.RejectedRequests[:0]

	for _, timestamp := range stats.RejectedRequests {
		if !timestamp.Before(cutoff) {
			recentRequests = append(recentRequests, timestamp)
		}
	}

	stats.RejectedRequests = recentRequests

	// Registra il nuovo rifiuto.
	stats.RejectedRequests = append(stats.RejectedRequests, now)

	// Controlla se è stata raggiunta la soglia.
	if len(stats.RejectedRequests) < s.threshold {
		return false, nil
	}

	// Evita notifiche ripetute durante il cooldown.
	if !stats.LastAlert.IsZero() &&
		now.Sub(stats.LastAlert) < s.cooldown {
		return false, nil
	}

	stats.LastAlert = now
	return true, nil
}
