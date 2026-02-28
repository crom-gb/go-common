package cache

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrNotFound is returned by Get and Exists when the requested key does not
// exist in the cache. Callers should compare with errors.Is(err, ErrNotFound).
var ErrNotFound = errors.New("cache: key not found")

// Cache is the primary interface for a key-value cache store. Implementations
// are expected to be safe for concurrent use.
//
// Typical usage:
//
//	c, err := cache.NewRedisCache(
//	    cache.WithAddr("localhost:6379"),
//	)
//	if err != nil { ... }
//	defer c.Close(ctx)
//
//	if err := c.Set(ctx, "key", []byte("value"), time.Minute); err != nil { ... }
//	val, err := c.Get(ctx, "key")
type Cache interface {
	// Get retrieves the value stored at key.
	// Returns ErrNotFound if the key does not exist.
	Get(ctx context.Context, key string) ([]byte, error)

	// Set stores value at key with the given TTL.
	// A TTL of 0 means the key persists until explicitly deleted.
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error

	// Delete removes one or more keys from the cache.
	// Missing keys are silently ignored.
	Delete(ctx context.Context, keys ...string) error

	// Exists reports whether all provided keys are present in the cache.
	Exists(ctx context.Context, keys ...string) (bool, error)

	// GetWithTTL retrieves the value stored at key along with its remaining TTL.
	// A TTL of -1 means the key exists but has no expiry.
	// Returns ErrNotFound if the key does not exist.
	GetWithTTL(ctx context.Context, key string) ([]byte, time.Duration, error)

	// Expire updates the TTL on an existing key.
	// Returns ErrNotFound if the key does not exist.
	Expire(ctx context.Context, key string, ttl time.Duration) error

	// Clear removes all keys from the cache store.
	// Use with caution in production — this flushes the entire database.
	Clear(ctx context.Context) error

	// Close flushes any pending operations and releases resources.
	// It should be called once on application exit (typically via defer in main).
	Close(ctx context.Context) error
}

// --- pipeline ------------------------------------------------------------

// Pipe is a write-only handle for batching cache commands inside a pipeline.
// Commands queued on a Pipe are buffered and sent to the server in a single
// round-trip when the enclosing Pipeline call returns. Results of individual
// commands are not available until after execution.
//
// Note: Get is intentionally absent. Use MGet (if available) or issue reads
// outside the pipeline.
type Pipe interface {
	// Set queues a SET command on the pipeline.
	Set(ctx context.Context, key string, value []byte, ttl time.Duration)
	// Delete queues a DEL command on the pipeline.
	Delete(ctx context.Context, keys ...string)
	// Expire queues an EXPIRE command on the pipeline.
	Expire(ctx context.Context, key string, ttl time.Duration)
}

// Pipeliner is implemented by cache backends that support command pipelining.
// It extends Cache with a Pipeline method for batching multiple write
// operations into a single network round-trip.
//
// Use a type assertion to access it:
//
//	if pl, ok := c.(cache.Pipeliner); ok {
//	    pl.Pipeline(ctx, func(pipe cache.Pipe) error {
//	        pipe.Set(ctx, "k1", v1, time.Minute)
//	        pipe.Set(ctx, "k2", v2, time.Minute)
//	        return nil
//	    })
//	}
type Pipeliner interface {
	Cache

	// Pipeline executes fn with a Pipe handle. All commands queued inside fn
	// are flushed to the server in a single round-trip after fn returns.
	// The first error encountered during execution is returned.
	Pipeline(ctx context.Context, fn func(Pipe) error) error
}

// --- batch ---------------------------------------------------------------

// BatchItem holds a single key-value entry with its TTL for use in batch
// write operations (e.g. MSet). A TTL of 0 means the key persists until
// explicitly deleted.
type BatchItem struct {
	Key   string
	Value []byte
	TTL   time.Duration
}

// GlobalCache extends Pipeliner with bulk read/write operations that minimise
// network round-trips — essential when the cache server is reached over the
// internet or a high-latency link.
//
// All implementations must also satisfy the embedded Cache and Pipeliner
// interfaces.
type GlobalCache interface {
	Pipeliner

	// MGet fetches multiple keys in a single round-trip.
	// The returned slice is parallel to keys: a nil element means the
	// corresponding key was not found (no ErrNotFound is returned for
	// individual missing keys).
	MGet(ctx context.Context, keys ...string) ([][]byte, error)

	// MSet stores multiple key-value pairs in a single round-trip.
	// Each BatchItem carries its own TTL; a TTL of 0 means no expiry.
	MSet(ctx context.Context, items []BatchItem) error
}

// --- global cache ------------------------------------------------------

var (
	globalMu    sync.RWMutex
	globalCache GlobalCache = noopCache{}
)

// SetDefault registers c as the process-wide default GlobalCache.
// Intended to be called once during application startup after NewRedisCache
// succeeds. Library code can then call Default() without needing a direct
// dependency on the cache instance.
func SetDefault(c GlobalCache) {
	globalMu.Lock()
	defer globalMu.Unlock()
	globalCache = c
}

// Default returns the process-wide GlobalCache set by SetDefault.
// If SetDefault has not been called it returns a no-op GlobalCache that
// discards all operations safely.
func Default() GlobalCache {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalCache
}

// --- noop -----------------------------------------------------------------

// noopCache is a GlobalCache that discards every operation. It is the default
// global cache before SetDefault is called, so library code never panics.
type noopCache struct{}

func (noopCache) Get(_ context.Context, _ string) ([]byte, error) {
	return nil, ErrNotFound
}
func (noopCache) Set(_ context.Context, _ string, _ []byte, _ time.Duration) error { return nil }
func (noopCache) Delete(_ context.Context, _ ...string) error                      { return nil }
func (noopCache) Exists(_ context.Context, _ ...string) (bool, error)              { return false, nil }
func (noopCache) GetWithTTL(_ context.Context, _ string) ([]byte, time.Duration, error) {
	return nil, 0, ErrNotFound
}
func (noopCache) Expire(_ context.Context, _ string, _ time.Duration) error { return nil }
func (noopCache) Clear(_ context.Context) error                             { return nil }
func (noopCache) Close(_ context.Context) error                             { return nil }
func (noopCache) Pipeline(_ context.Context, _ func(Pipe) error) error {
	return nil
}
func (noopCache) MGet(_ context.Context, keys ...string) ([][]byte, error) {
	return make([][]byte, len(keys)), nil
}
func (noopCache) MSet(_ context.Context, _ []BatchItem) error { return nil }
