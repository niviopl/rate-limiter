// Package middleware contains the HTTP layer that adapts incoming requests
// to the rate limiting business logic (internal/limiter). It only knows
// how to read a request (IP / API_KEY header) and how to translate a
// deny into the HTTP response required by the challenge; the actual
// limiting decision is delegated entirely to the Allower.
package middleware

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	tokenHeader = "API_KEY"
	blockedBody = "you have reached the maximum number of requests or actions allowed within a certain time frame"
)

// Allower is the subset of limiter.Limiter the middleware depends on. It is
// declared here, rather than imported as a concrete type, so this package
// only needs the business-rule contract and stays decoupled from the
// limiter package's implementation.
type Allower interface {
	Allow(ctx context.Context, key string, limit int64, blockDuration time.Duration) (bool, error)
}

// Config carries the rate limiting settings resolved from the
// application configuration (environment variables / .env).
type Config struct {
	// IPLimit is the maximum number of requests per second allowed for a
	// single IP address that does not present a known token.
	IPLimit int64
	// IPBlockDuration is how long an IP stays blocked after exceeding IPLimit.
	IPBlockDuration time.Duration

	// DefaultTokenLimit is the maximum number of requests per second
	// allowed for a token that is not present in TokenLimits.
	DefaultTokenLimit int64
	// TokenBlockDuration is how long a token stays blocked after
	// exceeding its limit.
	TokenBlockDuration time.Duration
	// TokenLimits allows specific tokens to override DefaultTokenLimit,
	// e.g. {"abc123": 100}.
	TokenLimits map[string]int64
}

// RateLimit returns middleware that enforces cfg using limiter to decide
// whether each request is allowed. Token-based configuration always takes
// precedence over IP-based configuration: any request carrying a known
// API_KEY header is limited using the token's rules instead of the
// caller's IP rules.
func RateLimit(limiter Allower, cfg Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, limit, blockDuration := resolve(r, cfg)

			allowed, err := limiter.Allow(r.Context(), key, limit, blockDuration)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}

			if !allowed {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(blockedBody))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// resolve determines the identifier, limit and block duration that apply
// to r, applying the token-over-IP precedence rule.
func resolve(r *http.Request, cfg Config) (key string, limit int64, blockDuration time.Duration) {
	if token := r.Header.Get(tokenHeader); token != "" {
		limit = cfg.DefaultTokenLimit
		if override, ok := cfg.TokenLimits[token]; ok {
			limit = override
		}
		return "token:" + token, limit, cfg.TokenBlockDuration
	}

	return "ip:" + clientIP(r), cfg.IPLimit, cfg.IPBlockDuration
}

// clientIP extracts the caller's IP address, honoring a leading
// X-Forwarded-For entry when the app sits behind a proxy/load balancer,
// and falling back to the request's RemoteAddr otherwise.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
			return first
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
