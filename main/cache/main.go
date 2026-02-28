package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"go-common/cache"
)

func main() {
	ctx := context.Background()

	// Initialize the Redis cache client.
	// By default it connects to localhost:6379.
	c, err := cache.NewRedisCache(
		cache.WithAddr("localhost:6379"),
		cache.WithPoolSize(5),
		cache.WithDialTimeout(3*time.Second),
	)
	if err != nil {
		log.Fatalf("failed to create cache: %v", err)
	}

	// Register as the global cache so library code can access it without
	// an explicit dependency on the cache instance.
	cache.SetDefault(c)

	// Always close on exit to cleanly release connections.
	defer func() {
		if err := c.Close(ctx); err != nil {
			log.Printf("cache close error: %v", err)
		}
	}()

	if err := run(ctx, c); err != nil {
		log.Fatalf("example failed: %v", err)
	}

	fmt.Println("cache example completed")
}

func run(ctx context.Context, c cache.Cache) error {
	const key = "user:42:profile"

	// --- Set ---------------------------------------------------------------
	payload := []byte(`{"id":42,"name":"Alice","email":"alice@example.com"}`)
	if err := c.Set(ctx, key, payload, 30*time.Second); err != nil {
		return fmt.Errorf("set: %w", err)
	}
	fmt.Printf("SET    %s  (ttl=30s)\n", key)

	// --- Exists ------------------------------------------------------------
	ok, err := c.Exists(ctx, key)
	if err != nil {
		return fmt.Errorf("exists: %w", err)
	}
	fmt.Printf("EXISTS %s → %v\n", key, ok)

	// --- Get ---------------------------------------------------------------
	val, err := c.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}
	fmt.Printf("GET    %s → %s\n", key, val)

	// --- Expire ------------------------------------------------------------
	if err := c.Expire(ctx, key, 5*time.Minute); err != nil {
		return fmt.Errorf("expire: %w", err)
	}
	fmt.Printf("EXPIRE %s  (ttl=5m)\n", key)

	// --- Delete ------------------------------------------------------------
	if err := c.Delete(ctx, key); err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	fmt.Printf("DEL    %s\n", key)

	// --- GetWithTTL -------------------------------------------------------
	if err := c.Set(ctx, key, payload, 10*time.Minute); err != nil {
		return fmt.Errorf("set for get_with_ttl: %w", err)
	}
	val2, ttl, err := c.GetWithTTL(ctx, key)
	if err != nil {
		return fmt.Errorf("get_with_ttl: %w", err)
	}
	fmt.Printf("GETWTTL %s → %s  (remaining ttl=~%s)\n", key, val2, ttl.Round(time.Second))

	// --- Pipeline (batch writes in one round-trip) -------------------------
	pl, ok := c.(cache.Pipeliner)
	if !ok {
		return fmt.Errorf("cache backend does not support pipelining")
	}
	err = pl.Pipeline(ctx, func(pipe cache.Pipe) error {
		pipe.Set(ctx, "batch:1", []byte("one"), time.Minute)
		pipe.Set(ctx, "batch:2", []byte("two"), time.Minute)
		pipe.Set(ctx, "batch:3", []byte("three"), time.Minute)
		return nil
	})
	if err != nil {
		return fmt.Errorf("pipeline: %w", err)
	}
	fmt.Println("PIPELINE  SET batch:1, batch:2, batch:3 (single round-trip)")

	// Confirm all three keys exist.
	ok, err = c.Exists(ctx, "batch:1", "batch:2", "batch:3")
	if err != nil {
		return fmt.Errorf("exists after pipeline: %w", err)
	}
	fmt.Printf("EXISTS batch:1,2,3 → %v\n", ok)

	// --- Clear -------------------------------------------------------------
	if err := c.Clear(ctx); err != nil {
		return fmt.Errorf("clear: %w", err)
	}
	fmt.Println("CLEAR  (all keys flushed)")

	// --- Get after clear (expect ErrNotFound) ------------------------------
	_, err = c.Get(ctx, key)
	if errors.Is(err, cache.ErrNotFound) {
		fmt.Printf("GET    %s → not found (expected after clear)\n", key)
	} else if err != nil {
		return fmt.Errorf("get after clear: %w", err)
	}

	return nil
}
