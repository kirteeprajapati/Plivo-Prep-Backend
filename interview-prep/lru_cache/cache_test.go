package lrucache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// INTERVIEW TIP: Always show you can write tests. Table-driven tests are Go idiomatic.

func TestLRUCache_BasicOperations(t *testing.T) {
	cache := New(3)

	// Test Put and Get
	cache.Put("a", 1)
	cache.Put("b", 2)
	cache.Put("c", 3)

	val, ok := cache.Get("a")
	if !ok || val.(int) != 1 {
		t.Errorf("expected 1, got %v", val)
	}

	// Verify length
	if cache.Len() != 3 {
		t.Errorf("expected length 3, got %d", cache.Len())
	}
}

func TestLRUCache_Eviction(t *testing.T) {
	cache := New(2)

	cache.Put("a", 1)
	cache.Put("b", 2)

	// This should evict "a" (least recently used)
	cache.Put("c", 3)

	// "a" should be gone
	if _, ok := cache.Get("a"); ok {
		t.Error("expected 'a' to be evicted")
	}

	// "b" and "c" should exist
	if _, ok := cache.Get("b"); !ok {
		t.Error("expected 'b' to exist")
	}
	if _, ok := cache.Get("c"); !ok {
		t.Error("expected 'c' to exist")
	}
}

func TestLRUCache_AccessOrder(t *testing.T) {
	cache := New(2)

	cache.Put("a", 1)
	cache.Put("b", 2)

	// Access "a" - this makes it most recently used
	cache.Get("a")

	// Add "c" - this should evict "b" (now the LRU)
	cache.Put("c", 3)

	// "a" should still exist (was accessed)
	if _, ok := cache.Get("a"); !ok {
		t.Error("expected 'a' to exist after access")
	}

	// "b" should be evicted
	if _, ok := cache.Get("b"); ok {
		t.Error("expected 'b' to be evicted")
	}
}

func TestLRUCache_Update(t *testing.T) {
	cache := New(2)

	cache.Put("a", 1)
	cache.Put("a", 100) // Update same key

	val, ok := cache.Get("a")
	if !ok || val.(int) != 100 {
		t.Errorf("expected 100, got %v", val)
	}

	// Length should still be 1
	if cache.Len() != 1 {
		t.Errorf("expected length 1, got %d", cache.Len())
	}
}

func TestLRUCache_TTL(t *testing.T) {
	cache := New(10)

	cache.PutWithTTL("temp", "value", 50*time.Millisecond)

	// Should exist immediately
	if _, ok := cache.Get("temp"); !ok {
		t.Error("expected 'temp' to exist")
	}

	// Wait for expiration
	time.Sleep(60 * time.Millisecond)

	// Should be expired now
	if _, ok := cache.Get("temp"); ok {
		t.Error("expected 'temp' to be expired")
	}
}

func TestLRUCache_Concurrent(t *testing.T) {
	// INTERVIEW TIP: Always test concurrent access for thread-safe structures
	cache := New(100)
	var wg sync.WaitGroup

	// Launch 100 writers
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cache.Put(fmt.Sprintf("key%d", i), i)
		}(i)
	}

	// Launch 100 readers
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cache.Get(fmt.Sprintf("key%d", i))
		}(i)
	}

	wg.Wait()

	// Should not panic or have race conditions
	if cache.Len() > 100 {
		t.Errorf("cache exceeded capacity: %d", cache.Len())
	}
}

func TestLRUCache_Stats(t *testing.T) {
	cache := New(10)

	cache.Put("a", 1)
	cache.Get("a") // hit
	cache.Get("b") // miss
	cache.Get("c") // miss

	hits, misses := cache.Stats()
	if hits != 1 {
		t.Errorf("expected 1 hit, got %d", hits)
	}
	if misses != 2 {
		t.Errorf("expected 2 misses, got %d", misses)
	}
}

// INTERVIEW TIP: Benchmark tests show you care about performance
func BenchmarkLRUCache_Put(b *testing.B) {
	cache := New(1000)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		cache.Put(fmt.Sprintf("key%d", i%1000), i)
	}
}

func BenchmarkLRUCache_Get(b *testing.B) {
	cache := New(1000)
	for i := 0; i < 1000; i++ {
		cache.Put(fmt.Sprintf("key%d", i), i)
	}
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		cache.Get(fmt.Sprintf("key%d", i%1000))
	}
}

func BenchmarkLRUCache_Concurrent(b *testing.B) {
	cache := New(1000)
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			if i%2 == 0 {
				cache.Put(fmt.Sprintf("key%d", i%100), i)
			} else {
				cache.Get(fmt.Sprintf("key%d", i%100))
			}
			i++
		}
	})
}
