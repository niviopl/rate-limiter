package limiter

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisStore is the Redis-backed implementation of the Store strategy
// required by the challenge. It keeps two kinds of keys per identifier:
// a counter key (with a TTL equal to the counting window) and a block key
// (with a TTL equal to the configured block duration).
type RedisStore struct {
	client *redis.Client
	prefix string
}

// incrementScript atomically increments the counter and, only on its
// first increment, sets its expiration. Doing both operations in a single
// Lua script avoids a race between INCR and EXPIRE across concurrent
// requests.
var incrementScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if tonumber(current) == 1 then
    redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return current
`)

// NewRedisStore creates a RedisStore. prefix namespaces every key written
// to Redis (e.g. "ratelimiter") so the limiter's keys never collide with
// other data sharing the same Redis instance.
func NewRedisStore(client *redis.Client, prefix string) *RedisStore {
	return &RedisStore{client: client, prefix: prefix}
}

func (s *RedisStore) counterKey(key string) string {
	return s.prefix + ":count:" + key
}

func (s *RedisStore) blockKey(key string) string {
	return s.prefix + ":block:" + key
}

func (s *RedisStore) Increment(ctx context.Context, key string, window time.Duration) (int64, error) {
	result, err := incrementScript.Run(ctx, s.client, []string{s.counterKey(key)}, window.Milliseconds()).Result()
	if err != nil {
		return 0, err
	}

	switch v := result.(type) {
	case int64:
		return v, nil
	default:
		return 0, nil
	}
}

func (s *RedisStore) Block(ctx context.Context, key string, duration time.Duration) error {
	return s.client.Set(ctx, s.blockKey(key), 1, duration).Err()
}

func (s *RedisStore) IsBlocked(ctx context.Context, key string) (bool, error) {
	n, err := s.client.Exists(ctx, s.blockKey(key)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
