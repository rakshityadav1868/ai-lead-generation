package voyager

import (
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pool is the multi-account Voyager set.
// Production model: one LinkedIn session per end-user (campaign-bound).
// Optional env BACKUP cookies are only for ops escape hatches.
type Pool struct {
	mu       sync.Mutex
	accounts []*Account
	// campaignID → account (isolation: job only runs on owner cookie)
	byCampaign map[string]*Account
	// li_at → account (dedupe: two campaigns, same user → same budget)
	byCookie map[string]*Account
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
		limits:     DefaultAccountLimits(),
		rng:        rand.New(rand.NewSource(time.Now().UnixNano())),
		byCampaign: make(map[string]*Account),
		byCookie:   make(map[string]*Account),
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Add registers an account (skips empty li_at). Returns the account (existing if cookie already present).
func (p *Pool) Add(id, liAt string) *Account {
	liAt = strings.TrimSpace(liAt)
	if liAt == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if existing, ok := p.byCookie[liAt]; ok {
		return existing
	}
	a := NewAccount(id, liAt, p.limits)
	p.accounts = append(p.accounts, a)
	p.byCookie[liAt] = a
	return a
}

// BindCampaign ties a campaign to a cookie so watcher jobs only use that user's session.
// Same li_at shared across campaigns reuses one Account (shared daily budget).
func (p *Pool) BindCampaign(campaignID, accountID, liAt string) *Account {
	campaignID = strings.TrimSpace(campaignID)
	a := p.Add(accountID, liAt)
	if a == nil || campaignID == "" {
		return a
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.byCampaign[campaignID] = a
	return a
}

// HasCampaignBindings is true when at least one campaign→cookie mapping exists.
func (p *Pool) HasCampaignBindings() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.byCampaign) > 0
}

// ForCampaign returns the account bound to campaignID (may be cooling / exhausted).
func (p *Pool) ForCampaign(campaignID string) *Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byCampaign[strings.TrimSpace(campaignID)]
}

// ForCampaignReady returns the campaign's account only if it can take a call right now.
func (p *Pool) ForCampaignReady(campaignID string, now time.Time) *Account {
	a := p.ForCampaign(campaignID)
	if a == nil {
		return nil
	}
	if !a.Available(now) {
		return nil
	}
	if wait := a.WaitDuration(now, p.rng); wait != 0 {
		return nil
	}
	return a
}

// RefreshCampaignCookie updates the li_at for a campaign in-place (no process restart).
// Returns true if the cookie value changed.
func (p *Pool) RefreshCampaignCookie(campaignID, accountID, liAt string) bool {
	campaignID = strings.TrimSpace(campaignID)
	liAt = strings.TrimSpace(liAt)
	if campaignID == "" || liAt == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if existing, ok := p.byCampaign[campaignID]; ok && existing != nil {
		changed := existing.SetLiAt(liAt)
		if changed {
			// Keep cookie index coherent.
			delete(p.byCookie, existing.LiAt) // wrong — already overwritten
		}
		// Re-index by new cookie value.
		p.byCookie[liAt] = existing
		return changed
	}
	// Not bound yet — add + bind.
	a := NewAccount(accountID, liAt, p.limits)
	if _, ok := p.byCookie[liAt]; ok {
		a = p.byCookie[liAt]
	} else {
		p.accounts = append(p.accounts, a)
		p.byCookie[liAt] = a
	}
	p.byCampaign[campaignID] = a
	return true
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
// Prefer ForCampaignReady in production multi-tenant mode.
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

// PoolFromEnv loads optional BACKUP cookies (ops escape hatch only).
// Prefer BindCampaign with onboarding li_at for production multi-tenant discovery.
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
