package redis

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/manager"
	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
	goredis "github.com/redis/go-redis/v9"
)

/*
 *
 *
 *
 *
 *
 */

const (
	keyPrefix  = "bucket:"
	maxRetries = 100
)

var (
	ErrTooManyConflicts = errors.New("troppi conflitti durante l'aggiornamento del bucket")
)

type Store struct {
	client *goredis.Client
}

func NewStore(client *goredis.Client) *Store {
	return &Store{
		client: client,
	}
}

func bucketKey(clientID string) string {
	return keyPrefix + clientID
}

// stateToMap converte lo stato del bucket nei campi del Redis Hash.
func stateToMap(state tokenbucket.State) map[string]interface{} {
	return map[string]interface{}{
		"capacity":         state.Capacity,
		"tokens":           state.Tokens,
		"refill_amount":    state.RefillAmount,
		"refill_period_ns": int64(state.RefillPeriod),
		"last_refill_ns":   state.LastRefillUnixNS,
		"refill_remainder": state.RefillRemainder,
	}
}

// mapToState ricostruisce lo stato a partire dai campi del Redis Hash.
func mapToState(values map[string]string) (tokenbucket.State, error) {
	var state tokenbucket.State

	parseInt := func(field string) (int64, error) {
		value, exists := values[field]
		if !exists {
			return 0, fmt.Errorf("campo Redis mancante: %s", field)
		}

		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("campo Redis non valido %s: %w", field, err)
		}

		return parsed, nil
	}

	var err error

	if state.Capacity, err = parseInt("capacity"); err != nil {
		return state, err
	}

	if state.Tokens, err = parseInt("tokens"); err != nil {
		return state, err
	}

	if state.RefillAmount, err = parseInt("refill_amount"); err != nil {
		return state, err
	}

	var period int64
	if period, err = parseInt("refill_period_ns"); err != nil {
		return state, err
	}
	state.RefillPeriod = time.Duration(period)

	if state.LastRefillUnixNS, err = parseInt("last_refill_ns"); err != nil {
		return state, err
	}

	var exists bool
	state.RefillRemainder, exists = values["refill_remainder"]
	if !exists {
		return state, errors.New("campo Redis mancante: refill_remainder")
	}

	// Verifichiamo che lo stato sia ricostruibile.
	if _, err := tokenbucket.NewBucketFromState(state); err != nil {
		return state, fmt.Errorf("stato bucket non valido: %w", err)
	}

	return state, nil
}

// readState legge lo stato di un bucket all'interno di una transazione WATCH.
func readState(
	ctx context.Context,
	tx *goredis.Tx,
	key string,
) (tokenbucket.State, error) {
	values, err := tx.HGetAll(ctx, key).Result()
	if err != nil {
		return tokenbucket.State{}, err
	}

	if len(values) == 0 {
		return tokenbucket.State{}, manager.ErrBucketNotFound
	}

	return mapToState(values)
}

// writeState salva lo stato completo del bucket usando una transazione Redis.
func writeState(
	ctx context.Context,
	tx *goredis.Tx,
	key string,
	state tokenbucket.State,
) error {
	_, err := tx.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.HSet(ctx, key, stateToMap(state))
		return nil
	})

	return err
}

// Create crea un nuovo bucket.
// WATCH impedisce che due Manager creino contemporaneamente
// lo stesso bucket sovrascrivendosi.

func (s *Store) Create(
	ctx context.Context,
	clientID string,
	state tokenbucket.State,
) error {
	key := bucketKey(clientID)
	totalStart := time.Now()

	log.Printf("[REDIS CREATE] client=%s starting", clientID)

	for attempt := 0; attempt < maxRetries; attempt++ {
		attemptStart := time.Now()

		var existsDuration time.Duration
		var writeDuration time.Duration

		err := s.client.Watch(ctx, func(tx *goredis.Tx) error {
			existsStart := time.Now()

			exists, err := tx.Exists(ctx, key).Result()
			existsDuration = time.Since(existsStart)

			if err != nil {
				return err
			}

			if exists > 0 {
				return manager.ErrBucketExists
			}

			writeStart := time.Now()

			_, err = tx.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
				pipe.HSet(ctx, key, stateToMap(state))
				return nil
			})

			writeDuration = time.Since(writeStart)
			return err
		}, key)

		attemptDuration := time.Since(attemptStart)

		if errors.Is(err, goredis.TxFailedErr) {
			log.Printf(
				"[REDIS CREATE] client=%s attempt=%d conflict duration=%s",
				clientID,
				attempt+1,
				attemptDuration,
			)
			continue
		}

		totalDuration := time.Since(totalStart)

		if err != nil {
			log.Printf(
				"[REDIS CREATE] client=%s attempt=%d error=%v exists=%s write=%s attempt_duration=%s total=%s",
				clientID,
				attempt+1,
				err,
				existsDuration,
				writeDuration,
				attemptDuration,
				totalDuration,
			)
			return err
		}

		log.Printf(
			"[REDIS CREATE] client=%s attempt=%d success exists=%s write=%s attempt_duration=%s total=%s",
			clientID,
			attempt+1,
			existsDuration,
			writeDuration,
			attemptDuration,
			totalDuration,
		)

		return nil
	}

	return ErrTooManyConflicts
}

// Consume legge, aggiorna e salva il bucket.
// Se un altro processo modifica la chiave durante il calcolo,
// la transazione fallisce e l'operazione viene ripetuta.
func (s *Store) Consume(
	ctx context.Context,
	clientID string,
	cost int64,
) (bool, int64, time.Duration, error) {
	key := bucketKey(clientID)

	var (
		allowed    bool
		remaining  int64
		retryAfter time.Duration
	)

	for attempt := 0; attempt < maxRetries; attempt++ {
		err := s.client.Watch(ctx, func(tx *goredis.Tx) error {

			// 1. Legge lo stato da Redis
			state, err := readState(ctx, tx, key)
			if err != nil {
				return err
			}

			// 2. Ricostruisce il Bucket
			bucket, err := tokenbucket.NewBucketFromState(state)
			if err != nil {
				return err
			}

			// 3. Calcola refill e consumo
			allowed, remaining, retryAfter, err = bucket.Consume(cost)
			if err != nil {
				return err
			}

			// Salviamo anche quando il consumo viene rifiutato:
			// il refill potrebbe aver aggiornato timestamp e residuo.
			newState := bucket.Snapshot()

			return writeState(ctx, tx, key, newState)
		}, key)

		if errors.Is(err, goredis.TxFailedErr) {
			continue
		}

		if err != nil {
			return false, 0, 0, err
		}

		return allowed, remaining, retryAfter, nil
	}

	return false, 0, 0, ErrTooManyConflicts
}

// Update aggiorna la configurazione del bucket.
// Prima applica il refill con i vecchi parametri.
func (s *Store) Update(
	ctx context.Context,
	clientID string,
	capacity int64,
	refillAmount int64,
	refillPeriod time.Duration,
) error {
	key := bucketKey(clientID)

	for attempt := 0; attempt < maxRetries; attempt++ {
		err := s.client.Watch(ctx, func(tx *goredis.Tx) error {
			state, err := readState(ctx, tx, key)
			if err != nil {
				return err
			}

			bucket, err := tokenbucket.NewBucketFromState(state)
			if err != nil {
				return err
			}

			if err := bucket.Update(
				capacity,
				refillAmount,
				refillPeriod,
			); err != nil {
				return err
			}

			return writeState(ctx, tx, key, bucket.Snapshot())
		}, key)

		if errors.Is(err, goredis.TxFailedErr) {
			continue
		}

		return err
	}

	return ErrTooManyConflicts
}

// Delete elimina il bucket.
// WATCH protegge anche questa operazione dalle modifiche concorrenti.
func (s *Store) Delete(
	ctx context.Context,
	clientID string,
) error {
	key := bucketKey(clientID)

	for attempt := 0; attempt < maxRetries; attempt++ {
		err := s.client.Watch(ctx, func(tx *goredis.Tx) error {
			exists, err := tx.Exists(ctx, key).Result()
			if err != nil {
				return err
			}

			if exists == 0 {
				return manager.ErrBucketNotFound
			}

			_, err = tx.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
				pipe.Del(ctx, key)
				return nil
			})

			return err
		}, key)

		if errors.Is(err, goredis.TxFailedErr) {
			continue
		}

		return err
	}

	return ErrTooManyConflicts
}
