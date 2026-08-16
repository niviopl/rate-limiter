// Package config loads the application configuration from environment
// variables (optionally populated from a .env file in the working
// directory), as required by the challenge.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config holds every setting the rate limiter and the HTTP server need.
type Config struct {
	ServerPort string

	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int

	// IPLimit is the maximum requests per second allowed per IP address.
	IPLimit int64
	// IPBlockDuration is how long an offending IP is blocked for.
	IPBlockDuration time.Duration

	// DefaultTokenLimit is the maximum requests per second allowed for a
	// token that has no specific override in TokenLimits.
	DefaultTokenLimit int64
	// TokenBlockDuration is how long an offending token is blocked for.
	TokenBlockDuration time.Duration
	// TokenLimits maps specific tokens to their own requests-per-second limit.
	TokenLimits map[string]int64
}

// Load reads configuration from environment variables, loading a .env
// file first when one is present (its absence is not an error).
func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		ServerPort:    getEnv("SERVER_PORT", "8080"),
		RedisHost:     getEnv("REDIS_HOST", "localhost"),
		RedisPort:     getEnv("REDIS_PORT", "6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
	}

	var err error

	if cfg.RedisDB, err = getEnvInt("REDIS_DB", 0); err != nil {
		return nil, err
	}

	if cfg.IPLimit, err = getEnvInt64("RATE_LIMITER_IP_LIMIT", 10); err != nil {
		return nil, err
	}
	ipBlockSeconds, err := getEnvInt64("RATE_LIMITER_IP_BLOCK_DURATION", 300)
	if err != nil {
		return nil, err
	}
	cfg.IPBlockDuration = time.Duration(ipBlockSeconds) * time.Second

	if cfg.DefaultTokenLimit, err = getEnvInt64("RATE_LIMITER_TOKEN_LIMIT", 100); err != nil {
		return nil, err
	}
	tokenBlockSeconds, err := getEnvInt64("RATE_LIMITER_TOKEN_BLOCK_DURATION", 300)
	if err != nil {
		return nil, err
	}
	cfg.TokenBlockDuration = time.Duration(tokenBlockSeconds) * time.Second

	cfg.TokenLimits = map[string]int64{}
	if raw := getEnv("RATE_LIMITER_TOKEN_LIMITS", ""); raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg.TokenLimits); err != nil {
			return nil, fmt.Errorf("invalid RATE_LIMITER_TOKEN_LIMITS (expected JSON object of token to limit): %w", err)
		}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return parsed, nil
}

func getEnvInt64(key string, fallback int64) (int64, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return parsed, nil
}
