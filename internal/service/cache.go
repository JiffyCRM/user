package service

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/JiffyCRM/user/internal/store"
)

type cacheEntry struct {
	user    store.User
	expires time.Time
}

// UserCache is a small TTL cache for profile reads. It is safe for concurrent
// use and expires entries lazily on access.
type UserCache struct {
	mu       sync.Mutex
	ttl      time.Duration
	maxItems int
	entries  map[uuid.UUID]cacheEntry
}

func NewUserCache(ttl time.Duration) *UserCache {
	return &UserCache{
		ttl:      ttl,
		maxItems: 4096,
		entries:  make(map[uuid.UUID]cacheEntry),
	}
}

func (c *UserCache) Get(id uuid.UUID) (store.User, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[id]
	if !ok {
		return store.User{}, false
	}
	if time.Now().After(entry.expires) {
		delete(c.entries, id)
		return store.User{}, false
	}
	return entry.user, true
}

func (c *UserCache) Put(id uuid.UUID, user store.User) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.evictExpiredLocked()
	if len(c.entries) >= c.maxItems {
		for key := range c.entries {
			delete(c.entries, key)
			break
		}
	}
	c.entries[id] = cacheEntry{user: user, expires: time.Now().Add(c.ttl)}
}

func (c *UserCache) Delete(id uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, id)
}

func (c *UserCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evictExpiredLocked()
	return len(c.entries)
}

func (c *UserCache) evictExpiredLocked() {
	now := time.Now()
	for id, entry := range c.entries {
		if now.After(entry.expires) {
			delete(c.entries, id)
		}
	}
}
