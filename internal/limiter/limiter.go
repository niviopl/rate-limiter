package limiter

import (
	"context"
	"time"
)

// window is the fixed size of the counting window: the challenge requires
// limiting the number of requests allowed per second.
const window = time.Second

// Limiter contains the rate limiting business rules. It is intentionally
// decoupled from both the HTTP layer (which calls it from a middleware)
// and the persistence layer (which it only sees through the Store
// interface / Strategy).
type Limiter struct {
	store Store
}

// NewLimiter creates a Limiter backed by the given persistence Strategy.
func NewLimiter(store Store) *Limiter {
	return &Limiter{store: store}
}

// Allow reports whether a new request identified by key should be allowed,
// given the maximum number of requests per second (limit) and how long a
// key should remain blocked once it exceeds that limit (blockDuration).
//
// key is expected to already identify the caller unambiguously (e.g.
// "ip:1.2.3.4" or "token:abc123"), and limit/blockDuration are expected to
// already reflect the precedence rule between token and IP configuration:
// callers (the middleware) are responsible for resolving those values
// before invoking Allow.
func (l *Limiter) Allow(ctx context.Context, key string, limit int64, blockDuration time.Duration) (bool, error) {
	if limit <= 0 {
		return true, nil
	}

	blocked, err := l.store.IsBlocked(ctx, key)
	if err != nil {
		return false, err
	}
	if blocked {
		return false, nil
	}

	count, err := l.store.Increment(ctx, key, window)
	if err != nil {
		return false, err
	}

	if count > limit {
		if err := l.store.Block(ctx, key, blockDuration); err != nil {
			return false, err
		}
		return false, nil
	}

	return true, nil
}
