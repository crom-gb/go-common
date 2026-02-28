package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Config holds all configuration for the Redis cache client.
type Config struct {
	// Addr is the Redis server address in "host:port" form.
	// Defaults to "localhost:6379".
	Addr string

	// Password is the optional AUTH password.
	Password string

	// DB is the Redis logical database index (0–15).
	// Defaults to 0.
	DB int

	// PoolSize is the maximum number of socket connections.
	// Defaults to 10.
	PoolSize int

	// DialTimeout is the timeout for establishing new connections.
	// Defaults to 5 seconds.
	DialTimeout time.Duration

	// ReadTimeout is the timeout for socket reads.
	// Defaults to 3 seconds.
	ReadTimeout time.Duration

	// WriteTimeout is the timeout for socket writes.
	// Defaults to 3 seconds.
	WriteTimeout time.Duration
}

func defaultConfig() Config {
	return Config{
		Addr:         "localhost:6379",
		DB:           0,
		PoolSize:     10,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	}
}

// Option is a functional option for configuring a Cache.
type Option func(*Config)

// WithAddr sets the Redis server address ("host:port").
func WithAddr(addr string) Option {
	return func(c *Config) { c.Addr = addr }
}

// WithPassword sets the Redis AUTH password.
func WithPassword(password string) Option {
	return func(c *Config) { c.Password = password }
}

// WithDB sets the Redis logical database index.
func WithDB(db int) Option {
	return func(c *Config) { c.DB = db }
}

// WithPoolSize sets the maximum number of socket connections in the pool.
func WithPoolSize(size int) Option {
	return func(c *Config) { c.PoolSize = size }
}

// WithDialTimeout sets the timeout for establishing new connections.
func WithDialTimeout(d time.Duration) Option {
	return func(c *Config) { c.DialTimeout = d }
}

// WithReadTimeout sets the timeout for socket reads.
func WithReadTimeout(d time.Duration) Option {
	return func(c *Config) { c.ReadTimeout = d }
}

// WithWriteTimeout sets the timeout for socket writes.
func WithWriteTimeout(d time.Duration) Option {
	return func(c *Config) { c.WriteTimeout = d }
}

// --- implementation -------------------------------------------------------

// RedisCache is the concrete Cache implementation backed by go-redis v9.
type RedisCache struct {
	client *redis.Client
}

// NewRedisCache creates a new GlobalCache backed by a Redis v9 client.
// It applies the provided options over sensible defaults, dials the server,
// and returns an error if the initial PING fails.
func NewRedisCache(opts ...Option) (GlobalCache, error) {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}

	client := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	})

	ctx, cancel := context.WithTimeout(context.Background(), cfg.DialTimeout)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("cache: redis ping failed: %w", err)
	}

	return &RedisCache{client: client}, nil
}

func (r *RedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	val, err := r.client.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("cache: get %q: %w", key, err)
	}
	return val, nil
}

func (r *RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := r.client.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("cache: set %q: %w", key, err)
	}
	return nil
}

func (r *RedisCache) Delete(ctx context.Context, keys ...string) error {
	if err := r.client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("cache: delete: %w", err)
	}
	return nil
}

func (r *RedisCache) Exists(ctx context.Context, keys ...string) (bool, error) {
	count, err := r.client.Exists(ctx, keys...).Result()
	if err != nil {
		return false, fmt.Errorf("cache: exists: %w", err)
	}
	return count == int64(len(keys)), nil
}

func (r *RedisCache) GetWithTTL(ctx context.Context, key string) ([]byte, time.Duration, error) {
	pipe := r.client.Pipeline()
	getCmd := pipe.Get(ctx, key)
	ttlCmd := pipe.PTTL(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return nil, 0, fmt.Errorf("cache: get_with_ttl %q: %w", key, err)
	}

	val, err := getCmd.Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, 0, ErrNotFound
		}
		return nil, 0, fmt.Errorf("cache: get_with_ttl %q: %w", key, err)
	}

	remaining, err := ttlCmd.Result()
	if err != nil {
		return nil, 0, fmt.Errorf("cache: get_with_ttl ttl %q: %w", key, err)
	}
	// PTTL returns -1 when the key has no expiry, -2 when the key doesn't exist.
	if remaining == -2*time.Millisecond {
		return nil, 0, ErrNotFound
	}

	return val, remaining, nil
}

func (r *RedisCache) Expire(ctx context.Context, key string, ttl time.Duration) error {
	ok, err := r.client.Expire(ctx, key, ttl).Result()
	if err != nil {
		return fmt.Errorf("cache: expire %q: %w", key, err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// --- pipeline ------------------------------------------------------------

// redisPipe wraps redis.Pipeliner and implements the Pipe interface.
type redisPipe struct{ p redis.Pipeliner }

func (rp *redisPipe) Set(ctx context.Context, key string, value []byte, ttl time.Duration) {
	rp.p.Set(ctx, key, value, ttl)
}

func (rp *redisPipe) Delete(ctx context.Context, keys ...string) {
	rp.p.Del(ctx, keys...)
}

func (rp *redisPipe) Expire(ctx context.Context, key string, ttl time.Duration) {
	rp.p.Expire(ctx, key, ttl)
}

// Pipeline implements Pipeliner. It runs fn with a Pipe backed by a
// go-redis pipeline and flushes all queued commands in a single round-trip.
func (r *RedisCache) Pipeline(ctx context.Context, fn func(Pipe) error) error {
	_, err := r.client.Pipelined(ctx, func(p redis.Pipeliner) error {
		return fn(&redisPipe{p: p})
	})
	if err != nil {
		return fmt.Errorf("cache: pipeline: %w", err)
	}
	return nil
}

func (r *RedisCache) Clear(ctx context.Context) error {
	if err := r.client.FlushDB(ctx).Err(); err != nil {
		return fmt.Errorf("cache: clear: %w", err)
	}
	return nil
}

func (r *RedisCache) Close(_ context.Context) error {
	if err := r.client.Close(); err != nil {
		return fmt.Errorf("cache: close: %w", err)
	}
	return nil
}

// --- batch ---------------------------------------------------------------

// MGet fetches multiple keys in a single MGET round-trip.
// The returned slice is parallel to keys; nil entries indicate a missing key.
func (r *RedisCache) MGet(ctx context.Context, keys ...string) ([][]byte, error) {
	vals, err := r.client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("cache: mget: %w", err)
	}
	out := make([][]byte, len(vals))
	for i, v := range vals {
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok {
			out[i] = []byte(s)
		}
	}
	return out, nil
}

// MSet stores multiple key-value pairs using a pipeline so each item's TTL
// is respected (Redis MSET does not support per-key expiry).
func (r *RedisCache) MSet(ctx context.Context, items []BatchItem) error {
	if len(items) == 0 {
		return nil
	}
	_, err := r.client.Pipelined(ctx, func(p redis.Pipeliner) error {
		for _, item := range items {
			p.Set(ctx, item.Key, item.Value, item.TTL)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("cache: mset: %w", err)
	}
	return nil
}
