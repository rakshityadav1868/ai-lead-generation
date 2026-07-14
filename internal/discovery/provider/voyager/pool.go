package voyager

import (
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pool is the multi-account Voyager rotation (1 user + env backups).
type Pool struct {
	mu       sync.Mutex
	accounts []*Account
	rr       int
	rng      *rand.Rand
	limits   AccountLimits
}

// PoolOption configures the pool.
type PoolOption func(*Pool)

// WithPoolLimits sets per-account limits for every account added later.
func WithPoolLimits(l AccountLimits) PoolOption {
	return func(p *Pool) { p.limits = l }
}

// WithRNG injects a deterministic RNG for tests.
func WithRNG(r *rand.Rand) PoolOption {
	return func(p *Pool) {
		if r != nil {
			p.rng = r
		}
	}
}

// NewPool builds an empty pool.
func NewPool(opts ...PoolOption) *Pool {
	p := &Pool{
		limits: DefaultAccountLimits(),
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Add registers an account (skips empty li_at).
func (p *Pool) Add(id, liAt string) {
	liAt = strings.TrimSpace(liAt)
	if liAt == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.accounts = append(p.accounts, NewAccount(id, liAt, p.limits))
}

// Len returns configured account count.
func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.accounts)
}

// Accounts returns a snapshot of accounts (for tests/metrics).
func (p *Pool) Accounts() []*Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*Account, len(p.accounts))
	copy(out, p.accounts)
	return out
}

// RNG returns the pool's RNG (for gap sampling in the Watcher).
func (p *Pool) RNG() *rand.Rand {
	return p.rng
}

// NextAvailable round-robins across accounts that can accept a call *right now*
// (budget + burst + gap). Returns nil when every account is cooling down or dead.
func (p *Pool) NextAvailable(now time.Time) *Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.accounts)
	if n == 0 {
		return nil
	}
	for i := 0; i < n; i++ {
		idx := (p.rr + i) % n
		a := p.accounts[idx]
		if !a.Available(now) {
			continue
		}
		if wait := a.WaitDuration(now, p.rng); wait != 0 {
			continue // still in inter-call gap or hard-disabled (-1)
		}
		p.rr = (idx + 1) % n
		return a
	}
	return nil
}

// SoonestWait is the minimum time until any account can take a call.
// 0 = someone is ready now; positive = sleep that long; -1 = no usable account today.
func (p *Pool) SoonestWait(now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.accounts) == 0 {
		return -1
	}
	anyHope := false
	var best time.Duration = -1
	for _, a := range p.accounts {
		w := a.WaitDuration(now, p.rng)
		if w < 0 {
			// disabled / daily exhausted for this account
			continue
		}
		anyHope = true
		// Also respect burst: Available false with positive WaitDuration is the burst wait.
		if !a.Available(now) {
			// WaitDuration already returns burst wait when burst full
			if w == 0 {
				// budget ok but Available false shouldn't happen without wait
				continue
			}
		}
		if w == 0 && a.Available(now) {
			return 0
		}
		if best < 0 || w < best {
			best = w
		}
	}
	if !anyHope {
		return -1
	}
	if best < 0 {
		return -1
	}
	return best
}

// PoolFromEnv loads the **heavy-work** account pool (BACKUP cookies only).
// User/onboarding li_at is intentionally NOT loaded here — that cookie is for
// outreach/invites (see server invite_job). userLiAt is ignored unless
// VOYAGER_INCLUDE_USER_COOKIE=1 (escape hatch).
//
// Backups (de-duped by cookie value):
//   - LINKEDIN_BACKUP_LI_AT_1..3
// SYSTEM_* is not loaded (avoid thrashing owner system cookies).
func PoolFromEnv(userLiAt string, opts ...PoolOption) *Pool {
	p := NewPool(opts...)
	seen := map[string]struct{}{}
	add := func(id, liAt string) {
		liAt = strings.TrimSpace(liAt)
		if liAt == "" {
			return
		}
		if _, ok := seen[liAt]; ok {
			return
		}
		seen[liAt] = struct{}{}
		p.Add(id, liAt)
	}
	includeUser := strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_INCLUDE_USER_COOKIE")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_INCLUDE_USER_COOKIE")), "true")
	if includeUser {
		if strings.TrimSpace(userLiAt) == "" {
			userLiAt = strings.TrimSpace(os.Getenv("LINKEDIN_USER_LI_AT"))
		}
		if strings.TrimSpace(userLiAt) == "" {
			userLiAt = strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT"))
		}
		add("user", userLiAt)
	}
	for i := 1; i <= 3; i++ {
		key := "LINKEDIN_BACKUP_LI_AT_" + strconv.Itoa(i)
		add("backup_"+strconv.Itoa(i), os.Getenv(key))
	}
	return p
}
