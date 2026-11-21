package tokenbucket

import (
	"testing"
)

//TODO: da risistemare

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
