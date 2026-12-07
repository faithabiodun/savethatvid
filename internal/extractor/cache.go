package extractor

import (
	"context"
	"sync"
	"time"
)

type cacheEntry struct {
	info      *MediaInfo
	expiresAt time.Time
}

// Cache is a thread-safe TTL cache for extracted media metadata.
type Cache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]cacheEntry
}

// NewCache creates a metadata cache with periodic expired-entry cleanup tied to ctx.
func NewCache(ctx context.Context, ttl time.Duration) *Cache {
	c := &Cache{
		ttl:     ttl,
		entries: make(map[string]cacheEntry),
	}

	go func() {
		ticker := time.NewTicker(ttl)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				c.evictExpired(now)
			}
		}
	}()

	return c
}

// Get retrieves a cached MediaInfo if present and not expired.
func (c *Cache) Get(key string) (*MediaInfo, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.info, true
}

// Set stores a MediaInfo in the cache with the configured TTL.
func (c *Cache) Set(key string, info *MediaInfo) {
	c.mu.Lock()
	c.entries[key] = cacheEntry{
		info:      info,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
}

func (c *Cache) evictExpired(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.entries {
		if now.After(v.expiresAt) {
			delete(c.entries, k)
		}
	}
}
