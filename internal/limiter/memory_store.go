package limiter

import (
	"context"
	"sync"
	"time"
)

// MemoryStore is an in-memory implementation of the Store strategy. It is
// useful for tests and as a reference for how the Redis-backed persistence
// could be swapped for a different mechanism without touching Limiter or
// the HTTP middleware.
type MemoryStore struct {
	mu       sync.Mutex
	counters map[string]*memoryCounter
	blocked  map[string]time.Time
}

type memoryCounter struct {
	value     int64
	expiresAt time.Time
}

// NewMemoryStore creates an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		counters: make(map[string]*memoryCounter),
		blocked:  make(map[string]time.Time),
	}
}

func (s *MemoryStore) Increment(_ context.Context, key string, window time.Duration) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	counter, ok := s.counters[key]
	if !ok || now.After(counter.expiresAt) {
		counter = &memoryCounter{value: 0, expiresAt: now.Add(window)}
		s.counters[key] = counter
	}
	counter.value++
	return counter.value, nil
}

func (s *MemoryStore) Block(_ context.Context, key string, duration time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.blocked[key] = time.Now().Add(duration)
	return nil
}

func (s *MemoryStore) IsBlocked(_ context.Context, key string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	until, ok := s.blocked[key]
	if !ok {
		return false, nil
	}
	if time.Now().After(until) {
		delete(s.blocked, key)
		return false, nil
	}
	return true, nil
}
