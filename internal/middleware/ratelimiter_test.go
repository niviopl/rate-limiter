package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nivioplima/rate-limiter/internal/limiter"
	"github.com/nivioplima/rate-limiter/internal/middleware"
)

func newTestHandler(cfg middleware.Config) http.Handler {
	rateLimiter := limiter.NewLimiter(limiter.NewMemoryStore())
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return middleware.RateLimit(rateLimiter, cfg)(next)
}

func doRequest(t *testing.T, handler http.Handler, remoteAddr, apiKey string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remoteAddr
	if apiKey != "" {
		req.Header.Set("API_KEY", apiKey)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestRateLimit_AllowsRequestsWithinIPLimit(t *testing.T) {
	cfg := middleware.Config{IPLimit: 2, IPBlockDuration: time.Minute}
	handler := newTestHandler(cfg)

	for i := 1; i <= 2; i++ {
		rec := doRequest(t, handler, "1.2.3.4:5555", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rec.Code)
		}
	}
}

func TestRateLimit_BlocksIPAfterExceedingLimit(t *testing.T) {
	const blockedBody = "you have reached the maximum number of requests or actions allowed within a certain time frame"
	cfg := middleware.Config{IPLimit: 2, IPBlockDuration: time.Minute}
	handler := newTestHandler(cfg)

	for i := 1; i <= 2; i++ {
		rec := doRequest(t, handler, "1.2.3.4:5555", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rec.Code)
		}
	}

	rec := doRequest(t, handler, "1.2.3.4:5555", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rec.Code)
	}
	if rec.Body.String() != blockedBody {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}
}

func TestRateLimit_DifferentIPsAreIndependent(t *testing.T) {
	cfg := middleware.Config{IPLimit: 1, IPBlockDuration: time.Minute}
	handler := newTestHandler(cfg)

	rec1 := doRequest(t, handler, "1.2.3.4:5555", "")
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}

	rec2 := doRequest(t, handler, "9.9.9.9:5555", "")
	if rec2.Code != http.StatusOK {
		t.Fatalf("a different IP should not be affected by another IP's limit, got %d", rec2.Code)
	}
}

// TestRateLimit_TokenTakesPrecedenceOverIP is the core precedence test
// required by the challenge: a request carrying a known API_KEY must be
// limited using the token's configuration, not the IP's, even when both
// requests originate from the exact same IP address.
func TestRateLimit_TokenTakesPrecedenceOverIP(t *testing.T) {
	cfg := middleware.Config{
		IPLimit:            2,
		IPBlockDuration:    time.Minute,
		DefaultTokenLimit:  10,
		TokenBlockDuration: time.Minute,
		TokenLimits:        map[string]int64{"vip-token": 5},
	}
	handler := newTestHandler(cfg)

	const sameIP = "1.2.3.4:5555"

	// Exhaust the IP-only limit (2 req/s) first.
	for i := 1; i <= 2; i++ {
		rec := doRequest(t, handler, sameIP, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("plain IP request %d: expected 200, got %d", i, rec.Code)
		}
	}
	blockedRec := doRequest(t, handler, sameIP, "")
	if blockedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("IP should now be blocked, got %d", blockedRec.Code)
	}

	// Requests from the very same IP, but carrying the vip-token (limit
	// 5), must still be allowed: the token's higher limit overrides the
	// IP's exhausted/blocked state.
	for i := 1; i <= 5; i++ {
		rec := doRequest(t, handler, sameIP, "vip-token")
		if rec.Code != http.StatusOK {
			t.Fatalf("token request %d: expected 200, got %d", i, rec.Code)
		}
	}

	// The 6th request with the token exceeds its own limit of 5.
	rec := doRequest(t, handler, sameIP, "vip-token")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected token to be blocked after exceeding its own limit, got %d", rec.Code)
	}
}

func TestRateLimit_UnknownTokenUsesDefaultTokenLimit(t *testing.T) {
	cfg := middleware.Config{
		IPLimit:            100,
		IPBlockDuration:    time.Minute,
		DefaultTokenLimit:  2,
		TokenBlockDuration: time.Minute,
		TokenLimits:        map[string]int64{"vip-token": 100},
	}
	handler := newTestHandler(cfg)

	for i := 1; i <= 2; i++ {
		rec := doRequest(t, handler, "1.2.3.4:5555", "some-other-token")
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rec.Code)
		}
	}

	rec := doRequest(t, handler, "1.2.3.4:5555", "some-other-token")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected token without override to hit the default token limit, got %d", rec.Code)
	}
}
