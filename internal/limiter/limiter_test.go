package limiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/nivioplima/rate-limiter/internal/limiter"
)

func TestLimiter_AllowsUpToLimit(t *testing.T) {
	l := limiter.NewLimiter(limiter.NewMemoryStore())
	ctx := context.Background()

	for i := 1; i <= 5; i++ {
		allowed, err := l.Allow(ctx, "ip:1.1.1.1", 5, time.Minute)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !allowed {
			t.Fatalf("request %d should have been allowed within the limit", i)
		}
	}
}

func TestLimiter_BlocksAfterExceedingLimit(t *testing.T) {
	l := limiter.NewLimiter(limiter.NewMemoryStore())
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		if _, err := l.Allow(ctx, "ip:1.1.1.1", 3, time.Minute); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	allowed, err := l.Allow(ctx, "ip:1.1.1.1", 3, time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Fatal("request exceeding the limit should have been denied")
	}
}

func TestLimiter_StaysBlockedForSubsequentRequests(t *testing.T) {
	l := limiter.NewLimiter(limiter.NewMemoryStore())
	ctx := context.Background()

	for i := 1; i <= 2; i++ {
		if _, err := l.Allow(ctx, "ip:1.1.1.1", 1, time.Minute); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	for i := 0; i < 3; i++ {
		allowed, err := l.Allow(ctx, "ip:1.1.1.1", 1, time.Minute)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if allowed {
			t.Fatalf("request %d should still be blocked", i)
		}
	}
}

func TestLimiter_AllowsAgainAfterBlockDurationExpires(t *testing.T) {
	l := limiter.NewLimiter(limiter.NewMemoryStore())
	ctx := context.Background()

	blockDuration := 1200 * time.Millisecond

	for i := 1; i <= 2; i++ {
		if _, err := l.Allow(ctx, "ip:1.1.1.1", 1, blockDuration); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	allowed, err := l.Allow(ctx, "ip:1.1.1.1", 1, blockDuration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Fatal("request should be blocked immediately after exceeding the limit")
	}

	time.Sleep(blockDuration + 300*time.Millisecond)

	allowed, err = l.Allow(ctx, "ip:1.1.1.1", 1, blockDuration)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !allowed {
		t.Fatal("request should be allowed again once the block duration and window have elapsed")
	}
}

func TestLimiter_IdentifiersAreIndependent(t *testing.T) {
	l := limiter.NewLimiter(limiter.NewMemoryStore())
	ctx := context.Background()

	if _, err := l.Allow(ctx, "ip:1.1.1.1", 1, time.Minute); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	blockedAllowed, err := l.Allow(ctx, "ip:1.1.1.1", 1, time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blockedAllowed {
		t.Fatal("second request from the same key should be blocked")
	}

	allowed, err := l.Allow(ctx, "ip:2.2.2.2", 1, time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !allowed {
		t.Fatal("a different key must not be affected by another key's block")
	}
}

func TestLimiter_ZeroOrNegativeLimitMeansUnlimited(t *testing.T) {
	l := limiter.NewLimiter(limiter.NewMemoryStore())
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		allowed, err := l.Allow(ctx, "ip:1.1.1.1", 0, time.Minute)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !allowed {
			t.Fatalf("request %d should be allowed when limit is not configured", i)
		}
	}
}
