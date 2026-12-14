package manager

import (
	"context"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/tokenbucket"
)

type BucketStore interface {
	Create(
		ctx context.Context,
		clientID string,
		state tokenbucket.State,
	) error

	Consume(
		ctx context.Context,
		clientID string,
		cost int64,
	) (bool, int64, time.Duration, error)

	Update(
		ctx context.Context,
		clientID string,
		capacity int64,
		refillAmount int64,
		refillPeriod time.Duration,
	) error

	Delete(
		ctx context.Context,
		clientID string,
	) error
}
