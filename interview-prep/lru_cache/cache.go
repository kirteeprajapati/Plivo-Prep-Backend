// Package lrucache implements an LRU (Least Recently Used) cache with O(1) operations.
//
// INTERVIEW TIP: This is Plivo's most asked question. Key points to mention:
// 1. Doubly linked list for O(1) removal and insertion
// 2. HashMap for O(1) key lookup
// 3. Thread-safe with sync.RWMutex for concurrent access
// 4. Move-to-front on access to maintain LRU order
package lrucache

import (
	"container/list"
	"errors"
	"sync"
	"time"
)

// Common errors - always define your errors as package-level variables
var (
	ErrKeyNotFound = errors.New("key not found")
	ErrCacheFull   = errors.New("cache is full and no eviction allowed")
)

// entry represents a cache entry stored in the linked list.
// INTERVIEW TIP: Keep the struct minimal - only what's needed
type entry struct {
	key       string
	value     interface{}
	expiresAt time.Time // Optional TTL support
}

// LRUCache implements a thread-safe LRU cache with O(1) operations.
//
// Time Complexity:
//   - Get: O(1)
//   - Put: O(1)
//   - Delete: O(1)
//
// Space Complexity: O(n) where n is the cache capacity
type LRUCache struct {
	capacity int
	items    map[string]*list.Element // O(1) lookup
	order    *list.List               // Doubly linked list for O(1) removal
	mu       sync.RWMutex             // Reader/writer lock for concurrency

	// Optional: Stats for monitoring (interview bonus point)
	hits   int64
	misses int64
}

// New creates a new LRU cache with the given capacity.
// INTERVIEW TIP: Always validate inputs in constructor
func New(capacity int) *LRUCache {
	if capacity <= 0 {
		capacity = 100 // sensible default
	}
	return &LRUCache{
		capacity: capacity,
		items:    make(map[string]*list.Element),
		order:    list.New(),
	}
}

// Get retrieves a value from the cache.
// Returns the value and true if found, nil and false otherwise.
//
// INTERVIEW TIP: Explain the two-step process:
// 1. Lookup in hashmap O(1)
// 2. Move to front of list O(1) - this maintains LRU order
func (c *LRUCache) Get(key string) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, exists := c.items[key]
	if !exists {
		c.misses++
		return nil, false
	}

	// Check TTL if set
	e := elem.Value.(*entry)
	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		// Entry expired - remove it
		c.removeElement(elem)
		c.misses++
		return nil, false
	}

	// Move to front - this is the "recently used" part
	// INTERVIEW TIP: This is O(1) because we have a pointer to the element
	c.order.MoveToFront(elem)
	c.hits++

	return e.value, true
}

// Put adds or updates a value in the cache.
// If the cache is at capacity, the least recently used item is evicted.
//
// INTERVIEW TIP: Explain the algorithm:
// 1. If key exists, update value and move to front
// 2. If cache is full, remove the back element (LRU)
// 3. Add new element to front
func (c *LRUCache) Put(key string, value interface{}) {
	c.PutWithTTL(key, value, 0) // 0 means no TTL
}

// PutWithTTL adds a value with an optional time-to-live.
// INTERVIEW TIP: TTL support shows you think about real-world requirements
func (c *LRUCache) PutWithTTL(key string, value interface{}, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Case 1: Key already exists - update it
	if elem, exists := c.items[key]; exists {
		c.order.MoveToFront(elem)
		e := elem.Value.(*entry)
		e.value = value
		if ttl > 0 {
			e.expiresAt = time.Now().Add(ttl)
		}
		return
	}

	// Case 2: Cache is full - evict LRU entry
	if c.order.Len() >= c.capacity {
		c.evictLRU()
	}

	// Case 3: Add new entry to front
	e := &entry{
		key:   key,
		value: value,
	}
	if ttl > 0 {
		e.expiresAt = time.Now().Add(ttl)
	}

	elem := c.order.PushFront(e)
	c.items[key] = elem
}

// Delete removes an entry from the cache.
// Returns true if the key existed, false otherwise.
func (c *LRUCache) Delete(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.items[key]; exists {
		c.removeElement(elem)
		return true
	}
	return false
}

// evictLRU removes the least recently used entry.
// INTERVIEW TIP: Always explain that Back() is O(1) for doubly linked list
func (c *LRUCache) evictLRU() {
	elem := c.order.Back()
	if elem != nil {
		c.removeElement(elem)
	}
}

// removeElement removes an element from both the list and the map.
// INTERVIEW TIP: Keep removal logic in one place (DRY principle)
func (c *LRUCache) removeElement(elem *list.Element) {
	c.order.Remove(elem) // O(1) removal from linked list
	e := elem.Value.(*entry)
	delete(c.items, e.key) // O(1) removal from hashmap
}

// Len returns the current number of items in the cache.
func (c *LRUCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.order.Len()
}

// Stats returns cache hit/miss statistics.
// INTERVIEW TIP: Monitoring is essential for production systems
func (c *LRUCache) Stats() (hits, misses int64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hits, c.misses
}

// HitRate returns the cache hit rate as a percentage.
func (c *LRUCache) HitRate() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	total := c.hits + c.misses
	if total == 0 {
		return 0
	}
	return float64(c.hits) / float64(total) * 100
}

// Clear removes all entries from the cache.
func (c *LRUCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*list.Element)
	c.order.Init()
	c.hits = 0
	c.misses = 0
}

// Keys returns all keys in the cache, ordered from most to least recently used.
// INTERVIEW TIP: Useful for debugging but explain it's O(n)
func (c *LRUCache) Keys() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	keys := make([]string, 0, c.order.Len())
	for elem := c.order.Front(); elem != nil; elem = elem.Next() {
		keys = append(keys, elem.Value.(*entry).key)
	}
	return keys
}
