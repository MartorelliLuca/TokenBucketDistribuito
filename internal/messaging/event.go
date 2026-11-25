package messaging

import (
	"encoding/json"
	"time"
)

// Event rappresenta un evento generato dal Gateway
// quando una richiesta viene rifiutata per mancanza di token.
type Event struct {
	ClientID  string    `json:"client_id"`
	EventType string    `json:"event_type"`
	Endpoint  string    `json:"endpoint"`
	Cost      float64   `json:"cost"`
	Timestamp time.Time `json:"timestamp"`
}

// Tipologie di eventi supportate.
const (
	EventTypeTokenExhausted = "token_exhausted"
)

// Serialize converte un Event in un messaggio JSON.
func (event Event) Serialize() ([]byte, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}

	return data, nil
}
