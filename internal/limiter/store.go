package limiter

import (
	"context"
	"time"
)

// Store is the persistence strategy used by the Limiter to keep track of
// request counters and blocked keys. Any backend (Redis, in-memory,
// Memcached, a SQL table, ...) can be plugged in by implementing this
// interface, which is the core of the Strategy pattern used in this
// project: the business logic in Limiter never depends on a concrete
// persistence technology, only on this contract.
type Store interface {
	// Increment increases the counter associated with key by 1. If the
	// counter does not exist yet, it is created with the given window as
	// its time-to-live, so it naturally resets once the window elapses.
	// It returns the counter value after the increment.
	Increment(ctx context.Context, key string, window time.Duration) (int64, error)

	// Block marks key as blocked for the given duration. While blocked,
	// IsBlocked must return true for that key.
	Block(ctx context.Context, key string, duration time.Duration) error

	// IsBlocked reports whether key is currently blocked.
	IsBlocked(ctx context.Context, key string) (bool, error)
}
