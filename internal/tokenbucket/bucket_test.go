package tokenbucket

import (
	"errors"
	"testing"
	"time"
)

//TODO: da risistemare

// Testa la creazione di un nuovo bucket con parametri validi.

func TestUpdateCapacity(t *testing.T) {
	bucket, err := NewBucket(10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	err = bucket.Update(5, 0, 0)
	if err != nil {
		t.Fatalf("Update() ha restituito un errore inatteso: %v", err)
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	if bucket.Capacity != 5 {
		t.Errorf("attesa capacità 5, ottenuta %d", bucket.Capacity)
	}
}

func TestUpdateRefillRate(t *testing.T) {
	bucket, err := NewBucket(10, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	err = bucket.Update(10, 5, time.Second)
	if err != nil {
		t.Fatalf("Update() ha restituito un errore inatteso: %v", err)
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	if bucket.RefillAmount != 5 {
		t.Errorf("atteso refill amount 5, ottenuto %d", bucket.RefillAmount)
	}

	if bucket.RefillPeriod != time.Second {
		t.Errorf("atteso refill period %v, ottenuto %v",
			time.Second, bucket.RefillPeriod)
	}
}

func TestUpdateCapacityClampsTokens(t *testing.T) {
	bucket, err := NewBucket(10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Portiamo i token da 10 a 9.
	_, _, _, err = bucket.Consume(1)
	if err != nil {
		t.Fatal(err)
	}

	// La nuova capacità è inferiore ai token attuali.
	err = bucket.Update(5, 0, 0)
	if err != nil {
		t.Fatalf("Update() ha restituito un errore inatteso: %v", err)
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	if bucket.Tokens != 5 {
		t.Errorf("attesi 5 token dopo il ridimensionamento, ottenuti %d", bucket.Tokens)
	}
}

func TestUpdatePreservesTokensWhenBelowCapacity(t *testing.T) {
	bucket, err := NewBucket(10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, _, _, err = bucket.Consume(4)
	if err != nil {
		t.Fatal(err)
	}

	// La nuova capacità è 8, superiore ai 6 token residui.
	err = bucket.Update(8, 0, 0)
	if err != nil {
		t.Fatalf("Update() ha restituito un errore inatteso: %v", err)
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	if bucket.Tokens != 6 {
		t.Errorf("attesi 6 token residui, ottenuti %d", bucket.Tokens)
	}
}

func TestUpdateInvalidCapacity(t *testing.T) {
	bucket, err := NewBucket(10, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	err = bucket.Update(0, 1, time.Second)

	if !errors.Is(err, ErrInvalidCapacity) {
		t.Fatalf("atteso ErrInvalidCapacity, ottenuto: %v", err)
	}
}

func TestUpdateInvalidRefillRate(t *testing.T) {
	bucket, err := NewBucket(10, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	err = bucket.Update(10, -1, time.Second)

	if !errors.Is(err, ErrInvalidRefillAmount) {
		t.Fatalf("atteso ErrInvalidRefillAmount, ottenuto: %v", err)
	}
}

func TestConsumeCostExceedsCapacity(t *testing.T) {
	bucket, err := NewBucket(5, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	allowed, remaining, retryAfter, err := bucket.Consume(6)

	if err != nil {
		t.Fatalf("errore inatteso: %v", err)
	}

	if allowed {
		t.Fatal("il consumo non avrebbe dovuto essere consentito")
	}

	if remaining != 5 {
		t.Errorf("attesi 5 token residui, ottenuti %d", remaining)
	}

	if retryAfter != -1 {
		t.Errorf("atteso retryAfter pari a -1, ottenuto %v", retryAfter)
	}
}

func TestConsumeInvalidCost(t *testing.T) {
	bucket, err := NewBucket(10, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	_, _, _, err = bucket.Consume(0)

	if !errors.Is(err, ErrInvalidCost) {
		t.Fatalf("atteso ErrInvalidCost, ottenuto: %v", err)
	}
}

func TestUpdateInvalidRefillPeriod(t *testing.T) {
	bucket, err := NewBucket(10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	err = bucket.Update(10, 0, -time.Second)

	if !errors.Is(err, ErrInvalidRefillPeriod) {
		t.Fatalf("atteso ErrInvalidRefillPeriod, ottenuto: %v", err)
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
