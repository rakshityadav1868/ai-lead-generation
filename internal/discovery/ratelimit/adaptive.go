package ratelimit

import (
	"context"
	"sync"
	"time"
)

// Semaphore is an adaptive counting semaphore that dynamically adjusts its
// concurrency limit based on the health of recent requests.
//
// Behaviour:
//   - After failThreshold consecutive failures  → capacity shrinks by 1 (floor = min).
//   - After recoverThreshold consecutive successes → capacity grows by 1 (ceil = max).
//   - Suggested values: failThreshold=5, recoverThreshold=20.
type Semaphore struct {
	mu                   sync.Mutex
	current              int // goroutines currently holding a slot
	capacity             int // current concurrency limit (adaptive)
	min, max             int
	consecutiveFails     int
	consecutiveSuccesses int
	failThreshold        int
	recoverThreshold     int
}

// NewSemaphore creates a semaphore starting at initial concurrency.
// initial is clamped to [min, max].
func NewSemaphore(initial, min, max, failThreshold, recoverThreshold int) *Semaphore {
	if initial < min {
		initial = min
	}
	if initial > max {
		initial = max
	}
	return &Semaphore{
		capacity:         initial,
		min:              min,
		max:              max,
		failThreshold:    failThreshold,
		recoverThreshold: recoverThreshold,
	}
}

// Acquire blocks until a concurrency slot is available or ctx is cancelled.
// Uses short polling (50 ms) to remain ctx-aware without a complex condition
// variable / waker setup.
func (s *Semaphore) Acquire(ctx context.Context) error {
	for {
		s.mu.Lock()
		if s.current < s.capacity {
			s.current++
			s.mu.Unlock()
			return nil
		}
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// Release returns a concurrency slot.
func (s *Semaphore) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current > 0 {
		s.current--
	}
}

// RecordSuccess notes a healthy request. Resets the failure streak and may
// grow capacity after recoverThreshold consecutive successes.
func (s *Semaphore) RecordSuccess() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consecutiveFails = 0
	s.consecutiveSuccesses++
	if s.consecutiveSuccesses >= s.recoverThreshold && s.capacity < s.max {
		s.capacity++
		s.consecutiveSuccesses = 0
	}
}

// RecordFailure notes a rate-limit event. Resets the success streak and may
// shrink capacity after failThreshold consecutive failures.
func (s *Semaphore) RecordFailure() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consecutiveSuccesses = 0
	s.consecutiveFails++
	if s.consecutiveFails >= s.failThreshold && s.capacity > s.min {
		s.capacity--
		s.consecutiveFails = 0
	}
}

// Current returns the current concurrency limit (thread-safe snapshot).
func (s *Semaphore) Current() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.capacity
}

// Active returns the number of goroutines currently holding a slot.
func (s *Semaphore) Active() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}
