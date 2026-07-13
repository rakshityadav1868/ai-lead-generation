package voyager

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

// AccountLimits are per-account Voyager safety ceilings (config-overridable).
type AccountLimits struct {
	// DailyReads is the hard ceiling of read-type calls per rolling 24h (default 90).
	DailyReads int
	// MinGap / MaxGap bound the inter-call delay (default 8s–15s).
	MinGap time.Duration
	MaxGap time.Duration
	// BurstWindow + BurstCap cap calls in a sliding window (default 10 / 10m).
	BurstWindow time.Duration
	BurstCap    int
}

// DefaultAccountLimits returns the locked production defaults from docs/new_arc.md.
func DefaultAccountLimits() AccountLimits {
	return AccountLimits{
		DailyReads:  90,
		MinGap:      8 * time.Second,
		MaxGap:      15 * time.Second,
		BurstWindow: 10 * time.Minute,
		BurstCap:    10,
	}
}

// Account is one LinkedIn session with independent budget, pacing, and health.
type Account struct {
	ID   string
	LiAt string

	limits AccountLimits

	mu            sync.Mutex
	dayStart      time.Time
	readsToday    int
	lastCall      time.Time
	burstTimes    []time.Time
	disabledUntil time.Time
	csrfToken     string
	csrfDay       time.Time
}

// NewAccount builds a paced account. limits zero-values are filled from defaults.
func NewAccount(id, liAt string, limits AccountLimits) *Account {
	d := DefaultAccountLimits()
	if limits.DailyReads <= 0 {
		limits.DailyReads = d.DailyReads
	}
	if limits.MinGap <= 0 {
		limits.MinGap = d.MinGap
	}
	if limits.MaxGap <= 0 {
		limits.MaxGap = d.MaxGap
	}
	if limits.MaxGap < limits.MinGap {
		limits.MaxGap = limits.MinGap
	}
	if limits.BurstWindow <= 0 {
		limits.BurstWindow = d.BurstWindow
	}
	if limits.BurstCap <= 0 {
		limits.BurstCap = d.BurstCap
	}
	return &Account{
		ID:     id,
		LiAt:   liAt,
		limits: limits,
	}
}

// Available reports whether the account can accept another call right now
// (not hard-stopped, daily budget remaining, burst room). Does not wait for gap.
func (a *Account) Available(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	if !a.disabledUntil.IsZero() && now.Before(a.disabledUntil) {
		return false
	}
	if a.readsToday >= a.limits.DailyReads {
		return false
	}
	a.pruneBurst(now)
	return len(a.burstTimes) < a.limits.BurstCap
}

// RemainingBudget returns remaining daily reads.
func (a *Account) RemainingBudget(now time.Time) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	left := a.limits.DailyReads - a.readsToday
	if left < 0 {
		return 0
	}
	return left
}

// SampleGap returns a human-like inter-call delay in [MinGap, MaxGap].
// Uses a log-normal-ish distribution (not uniform) so intervals look organic.
func (a *Account) SampleGap(rng *rand.Rand) time.Duration {
	min := float64(a.limits.MinGap)
	max := float64(a.limits.MaxGap)
	if max <= min {
		return a.limits.MinGap
	}
	// Log-uniform between min and max ≈ human spacing.
	u := rng.Float64()
	// Skew toward the middle-low of the range via log.
	t := math.Exp(u*math.Log(max/min)) * min / math.E * math.E // simplify: log-uniform
	t = min * math.Pow(max/min, u)
	return time.Duration(t)
}

// WaitDuration is how long to sleep before the next call is allowed (gap + burst).
// Returns 0 if ready now; negative if permanently unavailable today.
func (a *Account) WaitDuration(now time.Time, rng *rand.Rand) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	if !a.disabledUntil.IsZero() && now.Before(a.disabledUntil) {
		return -1
	}
	if a.readsToday >= a.limits.DailyReads {
		return -1
	}
	a.pruneBurst(now)
	if len(a.burstTimes) >= a.limits.BurstCap {
		// Wait until oldest burst slot falls out of the window.
		oldest := a.burstTimes[0]
		return oldest.Add(a.limits.BurstWindow).Sub(now)
	}
	if a.lastCall.IsZero() {
		return 0
	}
	need := a.SampleGap(rng)
	elapsed := now.Sub(a.lastCall)
	if elapsed >= need {
		return 0
	}
	return need - elapsed
}

// RecordSuccess consumes one daily read and records pacing timestamps.
func (a *Account) RecordSuccess(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	a.readsToday++
	a.lastCall = now
	a.burstTimes = append(a.burstTimes, now)
}

// HardStop zeros the remaining daily budget and removes the account until next day.
func (a *Account) HardStop(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	a.readsToday = a.limits.DailyReads
	a.disabledUntil = a.dayStart.Add(24 * time.Hour)
}

// IsHardStopped reports whether HardStop is active.
func (a *Account) IsHardStopped(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.disabledUntil.IsZero() && now.Before(a.disabledUntil)
}

// SetCSRF stores a day-sticky CSRF/JSESSIONID token.
func (a *Account) SetCSRF(token string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.csrfToken = token
	a.csrfDay = now.UTC().Truncate(24 * time.Hour)
}

// CSRF returns the sticky token if still valid for the UTC day.
func (a *Account) CSRF(now time.Time) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	day := now.UTC().Truncate(24 * time.Hour)
	if a.csrfDay.Equal(day) {
		return a.csrfToken
	}
	return ""
}

func (a *Account) rollDay(now time.Time) {
	day := now.UTC().Truncate(24 * time.Hour)
	if a.dayStart.IsZero() || day.After(a.dayStart) {
		a.dayStart = day
		a.readsToday = 0
		a.burstTimes = nil
		if !a.disabledUntil.IsZero() && !now.Before(a.disabledUntil) {
			a.disabledUntil = time.Time{}
		}
	}
}

func (a *Account) pruneBurst(now time.Time) {
	cut := now.Add(-a.limits.BurstWindow)
	i := 0
	for i < len(a.burstTimes) && a.burstTimes[i].Before(cut) {
		i++
	}
	if i > 0 {
		a.burstTimes = append([]time.Time(nil), a.burstTimes[i:]...)
	}
}

// ClassifyHTTPError returns true if the response indicates a hard-stop condition.
func ClassifyHTTPError(statusCode int, location string, body string) bool {
	if statusCode == 429 {
		return true
	}
	loc := location
	if loc == "" {
		loc = body
	}
	// Common LinkedIn challenge / login redirects.
	needles := []string{"/checkpoint", "/login", "/uas/login", "captcha", "challenge"}
	for _, n := range needles {
		if containsFold(loc, n) {
			return true
		}
	}
	if statusCode == 302 || statusCode == 303 || statusCode == 307 {
		for _, n := range []string{"/checkpoint", "/login", "/uas/login"} {
			if containsFold(location, n) {
				return true
			}
		}
	}
	return false
}

func containsFold(s, sub string) bool {
	if sub == "" {
		return false
	}
	return len(s) >= len(sub) && (s == sub || indexFold(s, sub) >= 0)
}

func indexFold(s, sub string) int {
	// ASCII-oriented case fold for path snippets.
	ls, lsub := make([]byte, len(s)), make([]byte, len(sub))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		ls[i] = c
	}
	for i := 0; i < len(sub); i++ {
		c := sub[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		lsub[i] = c
	}
	// naive search
	for i := 0; i+len(lsub) <= len(ls); i++ {
		ok := true
		for j := 0; j < len(lsub); j++ {
			if ls[i+j] != lsub[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}
