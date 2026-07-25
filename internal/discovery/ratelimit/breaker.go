package ratelimit

import (
	"context"
	"sync"
	"time"
)

type cbState int

const (
	stateClosed   cbState = iota // normal operation
	stateOpen                    // all requests paused
	stateHalfOpen                // one probe request allowed
)

// CircuitBreaker trips after threshold consecutive rate-limit signals (HTTP 429
// or CAPTCHA) and pauses all LinkedIn traffic for an exponentially growing
// cooldown: basePause → 2×basePause → 4×basePause, capped at maxPause.
// After the cooldown, one probe is allowed. Success resets the breaker; another
// failure extends the cooldown.
type CircuitBreaker struct {
	mu               sync.Mutex
	state            cbState
	consecutiveFails int
	threshold        int
	basePause        time.Duration
	maxPause         time.Duration
	level            int // counts openings for exponential doubling
	pauseUntil       time.Time
	activations      int
	recoveries       int
	longestPause     time.Duration
}

// NewCircuitBreaker creates a breaker with the given thresholds.
// Suggested defaults: threshold=5, basePause=30s, maxPause=120s.
func NewCircuitBreaker(threshold int, basePause, maxPause time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		threshold: threshold,
		basePause: basePause,
		maxPause:  maxPause,
	}
}

// Wait blocks while the breaker is OPEN. Returns nil when safe to proceed,
// or ctx.Err() if the context is cancelled.
func (cb *CircuitBreaker) Wait(ctx context.Context) error {
	for {
		cb.mu.Lock()
		state := cb.state
		pauseUntil := cb.pauseUntil
		cb.mu.Unlock()

		switch state {
		case stateClosed, stateHalfOpen:
			return nil

		case stateOpen:
			remaining := time.Until(pauseUntil)
			if remaining <= 0 {
				// Cooldown expired - transition to probe mode.
				cb.mu.Lock()
				if cb.state == stateOpen {
					cb.state = stateHalfOpen
				}
				cb.mu.Unlock()
				return nil
			}
			// Sleep at most 1 s so we can react to ctx cancellation promptly.
			sleep := remaining
			if sleep > time.Second {
				sleep = time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sleep):
			}
		}
	}
}

// RecordRateLimit records a 429 / captcha event and trips the breaker after
// threshold consecutive failures.
func (cb *CircuitBreaker) RecordRateLimit() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.consecutiveFails++
	if cb.consecutiveFails >= cb.threshold && cb.state == stateClosed {
		cb.trip()
	}
}

// RecordSuccess records a clean response, resets the failure streak, and closes
// the breaker if it was in half-open (probe) state.
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if cb.state == stateHalfOpen {
		cb.state = stateClosed
		cb.recoveries++
		cb.level = 0 // reset exponential doubling after successful recovery
	}
	cb.consecutiveFails = 0
}

// IsOpen returns true when the breaker is blocking requests.
func (cb *CircuitBreaker) IsOpen() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state == stateOpen
}

// Activations returns the total number of times the breaker has tripped.
func (cb *CircuitBreaker) Activations() int {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.activations
}

// Recoveries returns the number of successful probe recoveries.
func (cb *CircuitBreaker) Recoveries() int {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.recoveries
}

// LongestPause returns the longest single cooldown duration.
func (cb *CircuitBreaker) LongestPause() time.Duration {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.longestPause
}

// trip opens the breaker with an exponentially growing pause.
// Must be called with cb.mu held.
func (cb *CircuitBreaker) trip() {
	pause := cb.basePause
	for i := 0; i < cb.level; i++ {
		pause *= 2
		if pause >= cb.maxPause {
			pause = cb.maxPause
			break
		}
	}
	if pause > cb.longestPause {
		cb.longestPause = pause
	}
	cb.state = stateOpen
	cb.pauseUntil = time.Now().Add(pause)
	cb.activations++
	cb.level++
}
