package limiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/nivioplima/rate-limiter/internal/limiter"
)

func newTestRedisStore(t *testing.T) (*limiter.RedisStore, *miniredis.Miniredis) {
	t.Helper()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	return limiter.NewRedisStore(client, "ratelimiter-test"), mr
}

func TestRedisStore_IncrementCountsUp(t *testing.T) {
	store, _ := newTestRedisStore(t)
	ctx := context.Background()

	for i := int64(1); i <= 3; i++ {
		count, err := store.Increment(ctx, "ip:1.1.1.1", time.Second)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if count != i {
			t.Fatalf("expected count %d, got %d", i, count)
		}
	}
}

func TestRedisStore_IncrementResetsAfterWindow(t *testing.T) {
	store, mr := newTestRedisStore(t)
	ctx := context.Background()

	if _, err := store.Increment(ctx, "ip:1.1.1.1", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	mr.FastForward(2 * time.Second)

	count, err := store.Increment(ctx, "ip:1.1.1.1", time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected counter to reset to 1 after the window elapsed, got %d", count)
	}
}

func TestRedisStore_BlockAndIsBlocked(t *testing.T) {
	store, mr := newTestRedisStore(t)
	ctx := context.Background()

	blocked, err := store.IsBlocked(ctx, "ip:1.1.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blocked {
		t.Fatal("key should not be blocked yet")
	}

	if err := store.Block(ctx, "ip:1.1.1.1", 5*time.Minute); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	blocked, err = store.IsBlocked(ctx, "ip:1.1.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !blocked {
		t.Fatal("key should be blocked")
	}

	mr.FastForward(6 * time.Minute)

	blocked, err = store.IsBlocked(ctx, "ip:1.1.1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blocked {
		t.Fatal("key should no longer be blocked once the block duration elapses")
	}
}
