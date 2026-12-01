package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestUserCacheGetPutDelete(t *testing.T) {
	cache := NewUserCache(time.Minute)
	id := uuid.New()
	user := sampleUser(id, "Alice")

	if _, ok := cache.Get(id); ok {
		t.Fatal("empty cache returned a user")
	}

	cache.Put(id, user)
	got, ok := cache.Get(id)
	if !ok || got.Name != "Alice" {
		t.Fatalf("Get() = (%+v, %v), want Alice", got, ok)
	}
	if cache.Len() != 1 {
		t.Errorf("Len() = %d, want 1", cache.Len())
	}

	cache.Delete(id)
	if _, ok := cache.Get(id); ok {
		t.Error("Get() succeeded after Delete()")
	}
}

func TestUserCacheExpiry(t *testing.T) {
	cache := NewUserCache(20 * time.Millisecond)
	id := uuid.New()
	cache.Put(id, sampleUser(id, "Alice"))

	if cache.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", cache.Len())
	}
	time.Sleep(30 * time.Millisecond)

	if _, ok := cache.Get(id); ok {
		t.Error("Get() returned an expired entry")
	}
	if cache.Len() != 0 {
		t.Errorf("Len() = %d, want 0", cache.Len())
	}
}

func TestUserCacheEvictsWhenFull(t *testing.T) {
	cache := NewUserCache(time.Minute)
	cache.maxItems = 2

	for range 3 {
		id := uuid.New()
		cache.Put(id, sampleUser(id, "Alice"))
	}
	if cache.Len() != 2 {
		t.Errorf("Len() = %d, want 2", cache.Len())
	}
}

func TestWithCacheDisabledForNonPositiveTTL(t *testing.T) {
	svc := New(&fakeStore{}, &fakeIdentity{}, testLogger(), WithCache(0))
	if svc.cache != nil {
		t.Error("WithCache(0) enabled a cache")
	}
}
