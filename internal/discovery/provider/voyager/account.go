package voyager

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AccountLimits are per-account Voyager safety ceilings (config-overridable).
// DailyReads / gaps apply to each HTTP GET (not each watcher job).
// Search* counters track people/content search separately (Commercial Use Limit).
type AccountLimits struct {
	// DailyReads is the hard ceiling of ALL Voyager HTTP GETs per rolling 24h.
	DailyReads int
	// DailySearches caps people/content search endpoints per day (free CUL).
	DailySearches int
	// MonthlySearches caps search endpoints per calendar month (free ~250–300 CUL).
	MonthlySearches int
	// MinGap / MaxGap bound the inter-GET delay.
	MinGap time.Duration
	MaxGap time.Duration
	// BurstWindow + BurstCap cap GETs in a sliding window.
	// BurstCap high enough that normal 20–35s pacing never forces multi-minute waits.
	BurstWindow time.Duration
	BurstCap    int
}

// DefaultAccountLimits returns conservative per-account ceilings for user-cookie mode.
// Gaps ~20–35s: faster than 45–90 (bad UX) but not 1s bursts (flag risk).
func DefaultAccountLimits() AccountLimits {
	return AccountLimits{
		DailyReads:      120,
		DailySearches:   10,
		MonthlySearches: 240,
		MinGap:          20 * time.Second,
		MaxGap:          35 * time.Second,
		BurstWindow:     5 * time.Minute,
		BurstCap:        24, // ~ at 20s/gap, burst rarely trips; avoids 5m cool-downs
	}
}

// FastTestLimits is near-zero pacing for unit tests (never use in production).
func FastTestLimits() AccountLimits {
	return AccountLimits{
		DailyReads:      10_000,
		DailySearches:   10_000,
		MonthlySearches: 10_000,
		MinGap:          time.Microsecond,
		MaxGap:          time.Microsecond,
		BurstWindow:     time.Hour,
		BurstCap:        10_000,
	}
}

// LimitsFromEnv overrides defaults via env (optional).
//
//	VOYAGER_DAILY_READS=120
//	VOYAGER_DAILY_SEARCHES=10
//	VOYAGER_MONTHLY_SEARCHES=240
//	VOYAGER_MIN_GAP_SEC=20
//	VOYAGER_MAX_GAP_SEC=35
//	VOYAGER_BURST_CAP=24
func LimitsFromEnv() AccountLimits {
	l := DefaultAccountLimits()
	if v := os.Getenv("VOYAGER_DAILY_READS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			l.DailyReads = n
		}
	}
	if v := os.Getenv("VOYAGER_DAILY_SEARCHES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			l.DailySearches = n
		}
	}
	if v := os.Getenv("VOYAGER_MONTHLY_SEARCHES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			l.MonthlySearches = n
		}
	}
	if v := os.Getenv("VOYAGER_MIN_GAP_SEC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			l.MinGap = time.Duration(n) * time.Second
		}
	}
	if v := os.Getenv("VOYAGER_MAX_GAP_SEC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			l.MaxGap = time.Duration(n) * time.Second
		}
	}
	if v := os.Getenv("VOYAGER_BURST_CAP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			l.BurstCap = n
		}
	}
	if l.MaxGap < l.MinGap {
		l.MaxGap = l.MinGap
	}
	return l
}

// Account is one LinkedIn session with independent budget, pacing, and health.
type Account struct {
	ID   string
	LiAt string

	limits AccountLimits

	mu            sync.Mutex
	dayStart      time.Time
	readsToday    int
	searchesToday int
	monthStart    time.Time // UTC month bucket for Commercial Use Limit
	searchesMonth int
	lastCall      time.Time
	nextAllowed   time.Time // deterministic gap (do not re-sample every WaitDuration call)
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
	if limits.DailySearches <= 0 {
		limits.DailySearches = d.DailySearches
	}
	if limits.MonthlySearches <= 0 {
		limits.MonthlySearches = d.MonthlySearches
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
// Uses nextAllowed set at RecordSuccess — does NOT re-roll a random gap each call
// (re-rolling caused false "account not ready" skips).
func (a *Account) WaitDuration(now time.Time, rng *rand.Rand) time.Duration {
	_ = rng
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
		oldest := a.burstTimes[0]
		bw := oldest.Add(a.limits.BurstWindow).Sub(now)
		// Never force multi-minute surprise sleeps; cap burst wait at 2× MaxGap.
		capW := a.limits.MaxGap * 2
		if capW < 30*time.Second {
			capW = 30 * time.Second
		}
		if bw > capW {
			bw = capW
		}
		if bw > 0 {
			return bw
		}
	}
	if a.nextAllowed.IsZero() || !now.Before(a.nextAllowed) {
		return 0
	}
	return a.nextAllowed.Sub(now)
}

// RecordSuccess consumes one daily read (one HTTP GET) and schedules the next allowed call.
func (a *Account) RecordSuccess(now time.Time) {
	a.RecordSuccessWithRNG(now, rand.New(rand.NewSource(now.UnixNano())))
}

// RecordSuccessWithRNG is like RecordSuccess with an injectable RNG (tests).
func (a *Account) RecordSuccessWithRNG(now time.Time, rng *rand.Rand) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	a.readsToday++
	a.lastCall = now
	a.burstTimes = append(a.burstTimes, now)
	gap := a.limits.MinGap
	if rng != nil && a.limits.MaxGap > a.limits.MinGap {
		// inline sample without nested lock
		min := float64(a.limits.MinGap)
		max := float64(a.limits.MaxGap)
		u := rng.Float64()
		gap = time.Duration(min * math.Pow(max/min, u))
	}
	a.nextAllowed = now.Add(gap)
}

// Pace blocks until this account may perform another Voyager HTTP GET.
// Returns an error when the account is hard-stopped, daily budget is exhausted,
// or ctx is cancelled. Call once before every LinkedIn HTTP request.
//
// When wait > 2s, logs once so operators do not think the process hung
// (people-search log prints before GetJSON, which then paces 45–90s).
func (a *Account) Pace(ctx context.Context, rng *rand.Rand) error {
	if a == nil {
		return fmt.Errorf("voyager: nil account")
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	logged := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		now := time.Now()
		wait := a.WaitDuration(now, rng)
		if wait < 0 {
			return fmt.Errorf("voyager: account %s unavailable (daily budget or hard-stop)", a.ID)
		}
		if wait == 0 && a.Available(now) {
			return nil
		}
		if wait == 0 {
			// Available false but WaitDuration 0 — brief yield (burst edge).
			wait = 200 * time.Millisecond
		}
		if !logged && wait > 2*time.Second {
			logged = true
			slog.Info("voyager safe pace — waiting before next LinkedIn call",
				"account", a.ID,
				"wait", wait.Round(time.Second).String(),
				"note", "not stuck; ban-safe gap (usually 20–35s)",
			)
		}
		// Slice long waits so context cancel is responsive.
		slice := wait
		if slice > 5*time.Second {
			slice = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(slice):
		}
	}
}

// Limits returns a copy of the account's safety ceilings (for logging/metrics).
func (a *Account) Limits() AccountLimits {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.limits
}

// SetLiAt hot-swaps the session cookie without recreating the Account
// (preserves daily budget / pacing). Clears sticky CSRF so next call re-bootstraps.
// No-op if the cookie value is unchanged.
func (a *Account) SetLiAt(liAt string) bool {
	liAt = strings.TrimSpace(liAt)
	if liAt == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.LiAt == liAt {
		return false
	}
	a.LiAt = liAt
	a.csrfToken = ""
	a.csrfDay = time.Time{}
	return true
}

// HardStop zeros the remaining daily budget and removes the account until next day.
func (a *Account) HardStop(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	a.readsToday = a.limits.DailyReads
	a.disabledUntil = a.dayStart.Add(24 * time.Hour)
}

// SoftDisable pulls the account from rotation for a duration (e.g. dead li_at
// bootstrap failure). Unlike HardStop it does not burn the daily budget forever
// if the cookie is refreshed and process restarts after disabledUntil.
func (a *Account) SoftDisable(now time.Time, d time.Duration) {
	if d <= 0 {
		d = 2 * time.Hour
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	until := now.Add(d)
	if a.disabledUntil.IsZero() || until.After(a.disabledUntil) {
		a.disabledUntil = until
	}
}

// IsHardStopped reports whether HardStop/SoftDisable is active.
func (a *Account) IsHardStopped(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.disabledUntil.IsZero() && now.Before(a.disabledUntil)
}

// SetCSRF stores a day-sticky CSRF/JSESSIONID token.
// Empty token clears the sticky session (forces re-bootstrap).
func (a *Account) SetCSRF(token string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	token = strings.Trim(strings.TrimSpace(token), `"`)
	if token == "" {
		a.csrfToken = ""
		a.csrfDay = time.Time{}
		return
	}
	a.csrfToken = token
	a.csrfDay = now.UTC().Truncate(24 * time.Hour)
}

// CSRF returns the sticky token if still valid for the UTC day.
func (a *Account) CSRF(now time.Time) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.csrfToken == "" || a.csrfDay.IsZero() {
		return ""
	}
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
		a.searchesToday = 0
		a.burstTimes = nil
		if !a.disabledUntil.IsZero() && !now.Before(a.disabledUntil) {
			a.disabledUntil = time.Time{}
		}
	}
	// Calendar month for search Commercial Use Limit.
	month := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	if a.monthStart.IsZero() || month.After(a.monthStart) {
		a.monthStart = month
		a.searchesMonth = 0
	}
}

// CanSearch reports whether another people/content search is allowed (day + month).
func (a *Account) CanSearch(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	if a.searchesToday >= a.limits.DailySearches {
		return false
	}
	if a.searchesMonth >= a.limits.MonthlySearches {
		return false
	}
	return true
}

// RecordSearch counts one people/content search toward day + month CUL budgets.
func (a *Account) RecordSearch(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	a.searchesToday++
	a.searchesMonth++
}

// SearchBudgetLeft returns remaining daily and monthly search slots.
func (a *Account) SearchBudgetLeft(now time.Time) (dayLeft, monthLeft int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rollDay(now)
	dayLeft = a.limits.DailySearches - a.searchesToday
	if dayLeft < 0 {
		dayLeft = 0
	}
	monthLeft = a.limits.MonthlySearches - a.searchesMonth
	if monthLeft < 0 {
		monthLeft = 0
	}
	return dayLeft, monthLeft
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
