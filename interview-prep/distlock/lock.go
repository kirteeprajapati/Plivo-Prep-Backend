package distlock

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ============================================================================
// DISTRIBUTED LOCKING
// ============================================================================
//
// Problem:
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Multiple servers chal rahe hain (horizontal scaling)               │
//   │                                                                      │
//   │  Server 1 ─┐                                                         │
//   │            ├── Same SMS process kar rahe hain! ❌                    │
//   │  Server 2 ─┘                                                         │
//   │                                                                      │
//   │  Result:                                                             │
//   │    - Customer ko 2 baar SMS gaya                                     │
//   │    - Double billing                                                  │
//   │    - Data corruption                                                 │
//   └──────────────────────────────────────────────────────────────────────┘
//
// Solution: Distributed Lock
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Central Lock Store (Redis/Database)                                 │
//   │                                                                      │
//   │  Server 1: "Lock acquire karna hai for SMS msg_123"                  │
//   │  Redis: "OK, tumhare paas lock hai"                                  │
//   │                                                                      │
//   │  Server 2: "Lock acquire karna hai for SMS msg_123"                  │
//   │  Redis: "Nahi! Server 1 ke paas hai. Wait karo."                     │
//   │                                                                      │
//   │  Server 1: Process SMS → Release lock                                │
//   │  Server 2: Ab mil gaya lock → Process (if still needed)              │
//   └──────────────────────────────────────────────────────────────────────┘
//
// Implementation Options:
//   1. Redis: SETNX command (recommended)
//   2. Database: FOR UPDATE SKIP LOCKED
//   3. ZooKeeper: Distributed coordination
//   4. etcd: Distributed key-value store
//
// This file: In-memory implementation (for learning)
// Production: Use Redis-based implementation
//

// Errors
var (
	ErrLockNotAcquired = errors.New("failed to acquire lock")
	ErrLockNotHeld     = errors.New("lock not held by this owner")
	ErrLockExpired     = errors.New("lock has expired")
)

// ============================================================================
// LOCK STRUCT
// ============================================================================

// Lock - Ek distributed lock
type Lock struct {
	Key       string    // Lock ka unique key (e.g., "sms:msg_123")
	Owner     string    // Kisne lock kiya (e.g., "server_1:worker_5")
	ExpiresAt time.Time // Kab expire hoga
	AcquiredAt time.Time
}

// IsExpired - Kya lock expire ho gaya?
func (l *Lock) IsExpired() bool {
	return time.Now().After(l.ExpiresAt)
}

// TTL - Kitna time bacha hai
func (l *Lock) TTL() time.Duration {
	return time.Until(l.ExpiresAt)
}

// ============================================================================
// LOCK MANAGER - In-Memory Implementation
// ============================================================================
//
// NOTE: Yeh SIRF learning ke liye hai!
// Production mein Redis use karo.
//
// Redis implementation:
//   SETNX key value EX ttl  → Lock acquire
//   DEL key                  → Lock release
//   GET key                  → Check lock
//

// LockManager - Manages distributed locks
type LockManager struct {
	locks     map[string]*Lock
	mu        sync.Mutex
	onAcquire func(lock *Lock)
	onRelease func(key string)
}

// NewLockManager - Constructor
func NewLockManager() *LockManager {
	lm := &LockManager{
		locks: make(map[string]*Lock),
	}

	// Expired locks cleanup goroutine
	go lm.cleanupExpired()

	return lm
}

// ============================================================================
// ACQUIRE - Lock acquire karo
// ============================================================================
//
// Parameters:
//   key:   Lock ka unique key (e.g., "sms:msg_123")
//   owner: Kaun lock kar raha hai (e.g., "server_1:worker_5")
//   ttl:   Lock kitni der valid rahega
//
// Returns:
//   *Lock: Agar acquire hua
//   error: Agar nahi hua (kisi aur ke paas hai)
//
// Redis equivalent:
//   SET key owner NX EX ttl
//   NX = Only if Not eXists
//   EX = Expiry in seconds
//

func (lm *LockManager) Acquire(key, owner string, ttl time.Duration) (*Lock, error) {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	now := time.Now()

	// Check if lock exists and is not expired
	if existing, ok := lm.locks[key]; ok {
		if !existing.IsExpired() {
			// Lock kisi aur ke paas hai
			return nil, fmt.Errorf("%w: held by %s, expires in %v",
				ErrLockNotAcquired, existing.Owner, existing.TTL())
		}
		// Lock expired hai, overwrite kar sakte hain
	}

	// Naya lock create karo
	lock := &Lock{
		Key:        key,
		Owner:      owner,
		ExpiresAt:  now.Add(ttl),
		AcquiredAt: now,
	}

	lm.locks[key] = lock

	// Callback
	if lm.onAcquire != nil {
		lm.onAcquire(lock)
	}

	return lock, nil
}

// ============================================================================
// RELEASE - Lock release karo
// ============================================================================
//
// IMPORTANT: Sirf owner hi release kar sakta hai!
//   Agar Server 1 ne lock kiya, toh Server 2 release nahi kar sakta.
//
// Redis equivalent:
//   if GET key == owner then DEL key
//   (Lua script for atomicity)
//

func (lm *LockManager) Release(key, owner string) error {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	lock, ok := lm.locks[key]
	if !ok {
		return ErrLockNotHeld
	}

	// Verify owner
	if lock.Owner != owner {
		return fmt.Errorf("%w: owned by %s, not %s", ErrLockNotHeld, lock.Owner, owner)
	}

	delete(lm.locks, key)

	// Callback
	if lm.onRelease != nil {
		lm.onRelease(key)
	}

	return nil
}

// ============================================================================
// EXTEND - Lock ki TTL extend karo
// ============================================================================
//
// Use case:
//   Lock 30 sec ke liye liya, lekin kaam 25 sec mein ho gaya.
//   Extend karo taaki aur 30 sec mil jayein.
//
// IMPORTANT: Sirf owner extend kar sakta hai!
//

func (lm *LockManager) Extend(key, owner string, additionalTTL time.Duration) error {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	lock, ok := lm.locks[key]
	if !ok {
		return ErrLockNotHeld
	}

	if lock.Owner != owner {
		return fmt.Errorf("%w: owned by %s", ErrLockNotHeld, lock.Owner)
	}

	if lock.IsExpired() {
		return ErrLockExpired
	}

	// Extend expiry
	lock.ExpiresAt = lock.ExpiresAt.Add(additionalTTL)

	return nil
}

// ============================================================================
// TRY ACQUIRE - Non-blocking acquire
// ============================================================================
//
// Acquire():    Lock nahi mila toh error return
// TryAcquire(): Lock nahi mila toh false return (no error)
//

func (lm *LockManager) TryAcquire(key, owner string, ttl time.Duration) bool {
	_, err := lm.Acquire(key, owner, ttl)
	return err == nil
}

// ============================================================================
// ACQUIRE WITH RETRY - Wait karke acquire karo
// ============================================================================
//
// Usage:
//   lock, err := lm.AcquireWithRetry(ctx, "sms:123", "server1", 30*time.Second,
//       10,                    // Max 10 attempts
//       100*time.Millisecond,  // 100ms between retries
//   )
//

func (lm *LockManager) AcquireWithRetry(
	ctx context.Context,
	key, owner string,
	ttl time.Duration,
	maxRetries int,
	retryInterval time.Duration,
) (*Lock, error) {
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		// Check context
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		// Try to acquire
		lock, err := lm.Acquire(key, owner, ttl)
		if err == nil {
			return lock, nil
		}

		lastErr = err

		// Wait before retry
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryInterval):
			// Continue to next attempt
		}
	}

	return nil, fmt.Errorf("failed after %d attempts: %w", maxRetries, lastErr)
}

// ============================================================================
// WITH LOCK - Convenient wrapper
// ============================================================================
//
// Usage:
//   err := lm.WithLock("sms:123", "server1", 30*time.Second, func() error {
//       // Protected code here
//       return sendSMS(...)
//   })
//
// Automatically acquires and releases lock
//

func (lm *LockManager) WithLock(key, owner string, ttl time.Duration, fn func() error) error {
	lock, err := lm.Acquire(key, owner, ttl)
	if err != nil {
		return err
	}

	// Defer release
	defer lm.Release(key, owner)

	// Execute protected function
	return fn()
}

// ============================================================================
// CLEANUP - Expired locks delete karo
// ============================================================================

func (lm *LockManager) cleanupExpired() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		lm.mu.Lock()
		now := time.Now()
		for key, lock := range lm.locks {
			if now.After(lock.ExpiresAt) {
				delete(lm.locks, key)
			}
		}
		lm.mu.Unlock()
	}
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// IsLocked - Kya key locked hai?
func (lm *LockManager) IsLocked(key string) bool {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	lock, ok := lm.locks[key]
	if !ok {
		return false
	}
	return !lock.IsExpired()
}

// GetLock - Lock details lo
func (lm *LockManager) GetLock(key string) (*Lock, bool) {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	lock, ok := lm.locks[key]
	if !ok || lock.IsExpired() {
		return nil, false
	}
	return lock, true
}

// Count - Total active locks
func (lm *LockManager) Count() int {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	count := 0
	now := time.Now()
	for _, lock := range lm.locks {
		if now.Before(lock.ExpiresAt) {
			count++
		}
	}
	return count
}

// SetCallbacks - Callbacks set karo (monitoring ke liye)
func (lm *LockManager) SetCallbacks(onAcquire func(*Lock), onRelease func(string)) {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	lm.onAcquire = onAcquire
	lm.onRelease = onRelease
}
