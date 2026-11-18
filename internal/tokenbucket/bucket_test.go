package tokenbucket

import (
	"sync"
	"testing"
	"time"
)

// Testa la creazione di un nuovo bucket con parametri validi.
func TestNewBucket(t *testing.T) {
	bucket, err := NewBucket(10, 2)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}

	if bucket.Capacity != 10 {
		t.Errorf("capacità attesa 10, invece %f", bucket.Capacity)
	}

	if bucket.Tokens != 10 {
		t.Errorf("token attesi 10, invece %f", bucket.Tokens)
	}

	if bucket.RefillRate != 2 {
		t.Errorf("tasso di riempimento atteso 2, invece %f", bucket.RefillRate)
	}

	if bucket.LastRefill.IsZero() {
		t.Error("LastRefill dovrebbe essere inizializzato")
	}
}

// Testa la creazione di un bucket con capacità non valida.
func TestNewBucketInvalidCapacity(t *testing.T) {
	_, err := NewBucket(0, 2)

	if err == nil {
		t.Error("atteso un errore per capacità pari a zero")
	}

	_, err = NewBucket(-5, 2)

	if err == nil {
		t.Error("atteso un errore per capacità negativa")
	}
}

// Testa la creazione di un bucket con tasso di riempimento negativo.
func TestNewBucketNegativeRefillRate(t *testing.T) {
	_, err := NewBucket(10, -1)

	if err == nil {
		t.Error("atteso un errore per tasso di riempimento negativo")
	}
}

// Testa la creazione di un bucket con tasso di riempimento zero.
func TestNewBucketZeroRefillRate(t *testing.T) {
	bucket, err := NewBucket(10, 0)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}

	if bucket.RefillRate != 0 {
		t.Errorf("tasso di riempimento atteso 0, invece %f", bucket.RefillRate)
	}
}

// Testa che una richiesta con costo inferiore ai token disponibili venga consentita.
func TestAllowSuccessfulRequest(t *testing.T) {
	bucket, _ := NewBucket(10, 0)

	allowed, err := bucket.Allow(3)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}

	if !allowed {
		t.Error("la richiesta dovrebbe essere consentita")
	}

	if bucket.Tokens != 7 {
		t.Errorf("token attesi 7, invece %f", bucket.Tokens)
	}
}

// Testa che una richiesta con costo superiore ai token disponibili venga rifiutata.
func TestAllowInsufficientTokens(t *testing.T) {
	bucket, _ := NewBucket(10, 0)

	allowed, err := bucket.Allow(12)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}

	if allowed {
		t.Error("la richiesta dovrebbe essere rifiutata")
	}

	if bucket.Tokens != 10 {
		t.Errorf("token attesi 10, invece %f", bucket.Tokens)
	}
}

// Testa che un costo non valido (zero o negativo) restituisca un errore.
func TestAllowInvalidCost(t *testing.T) {
	bucket, _ := NewBucket(10, 0)

	_, err := bucket.Allow(0)

	if err == nil {
		t.Error("atteso un errore per costo pari a zero")
	}

	_, err = bucket.Allow(-1)

	if err == nil {
		t.Error("atteso un errore per costo negativo")
	}
}

// Testa il meccanismo di riempimento del bucket nel tempo.
func TestRefill(t *testing.T) {
	bucket, _ := NewBucket(10, 2)

	bucket.Tokens = 2
	bucket.LastRefill = time.Now().Add(-2 * time.Second)

	bucket.refill()

	// Dopo circa 2 secondi devono esserci circa 6 token.
	if bucket.Tokens < 5.9 || bucket.Tokens > 6.1 {
		t.Errorf("token attesi circa 6, invece %f", bucket.Tokens)
	}
}

// Testa il comportamento del bucket con richieste concorrenti.
func TestAllowConcurrentRequests(t *testing.T) {
	// Creiamo un bucket con 100 token e refill disabilitato.
	bucket, err := NewBucket(100, 0)
	if err != nil {
		t.Fatalf("errore nella creazione del bucket: %v", err)
	}

	const numRequests = 1000

	// WaitGroup per sincronizzare le goroutine.
	var wg sync.WaitGroup

	// Canale per contare le richieste autorizzate.
	allowed := make(chan bool, numRequests)

	// Avviamo 1000 goroutine contemporaneamente.
	for i := 0; i < numRequests; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			ok, err := bucket.Allow(1)
			if err != nil {
				t.Errorf("errore durante Allow: %v", err)
				return
			}

			if ok {
				allowed <- true
			}
		}()
	}

	// Aspettiamo che tutte le goroutine abbiano terminato.
	wg.Wait()
	close(allowed)

	// Contiamo le richieste autorizzate.
	allowedCount := 0
	for range allowed {
		allowedCount++
	}

	// Devono essere autorizzate esattamente 100 richieste.
	if allowedCount != 100 {
		t.Errorf("richieste autorizzate: attese 100, ottenute %d", allowedCount)
	}

	// Non devono rimanere token.
	if bucket.Tokens != 0 {
		t.Errorf("token rimanenti: attesi 0, ottenuti %f", bucket.Tokens)
	}
}

/* go test -v -count=1 ./internal/tokenbucket
*
* go test					Compila ed esegue i test di un package Go
* -v						Stampa il nome di ogni test man mano che viene eseguito. Senza -v, vedrei solo PASS o FAIL a fine esecuzione.
* -count=1					Disabilita la cache dei risultati. Go memorizza i risultati di test già fatti (se i sorgenti non sono cambiati) e li riusa
* 							senza ri-eseguire. -count=1 forza sempre l'esecuzione reale, anche se i file non sono stati modificati.
* ./internal/tokenbucket	Il package su cui eseguire i test. Qui: il package nel percorso internal/tokenbucket relativo alla root del modulo.
*
 */

/* go test -race -count=1 ./internal/tokenbucket
*
* race						Attiva il race detector: un oggetto che instrumenta il binario in compilazione e monitora ogni accesso a memoria
* 							per rilevare data race (due accessi concorrenti, almeno uno dei quali è una scrittura, senza sincronizzazione).
*
 */
