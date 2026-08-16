package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/nivioplima/rate-limiter/internal/config"
	"github.com/nivioplima/rate-limiter/internal/limiter"
	"github.com/nivioplima/rate-limiter/internal/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisHost + ":" + cfg.RedisPort,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer redisClient.Close()

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := redisClient.Ping(pingCtx).Err(); err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}

	store := limiter.NewRedisStore(redisClient, "ratelimiter")
	rateLimiter := limiter.NewLimiter(store)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("request allowed"))
	})

	handler := middleware.RateLimit(rateLimiter, middleware.Config{
		IPLimit:            cfg.IPLimit,
		IPBlockDuration:    cfg.IPBlockDuration,
		DefaultTokenLimit:  cfg.DefaultTokenLimit,
		TokenBlockDuration: cfg.TokenBlockDuration,
		TokenLimits:        cfg.TokenLimits,
	})(mux)

	addr := ":" + cfg.ServerPort
	log.Printf("rate limiter server listening on %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
