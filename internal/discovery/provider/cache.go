package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Caching turns a paid provider call into a free one on repeat. Provider results
// are deterministic for a given (capability, ICP), so a keyed cache with a TTL
// means the same discovery within the freshness window costs $0. This matters
// most on a free-tier budget (Apify's $5/month) where every re-run otherwise
// burns credit.

// Cache is the pluggable store behind CachingProvider. Implementations must be
// safe for concurrent use.
type Cache interface {
	Get(key string) (FetchResult, bool)
	Set(key string, val FetchResult)
}

// CachingProvider decorates any Provider with a Cache. It is itself a Provider,
// so callers/registry never know caching is present.
type CachingProvider struct {
	inner Provider
	cache Cache
}

// WithCache wraps p so its Fetch results are cached. A nil cache returns p
// unchanged (caching disabled).
func WithCache(p Provider, c Cache) Provider {
	if c == nil {
		return p
	}
	return &CachingProvider{inner: p, cache: c}
}

func (c *CachingProvider) Name() string                 { return c.inner.Name() }
func (c *CachingProvider) Capabilities() []Capability   { return c.inner.Capabilities() }

// Fetch returns a cached result when present, otherwise calls the inner provider
// and stores the result. Errors are never cached (a transient failure must not
// poison the window). Empty results are likewise not cached: an upstream actor
// that returns an empty set under rate-limiting/throttling would otherwise be
// frozen as "no results" for the whole TTL, suppressing real data on later runs.
func (c *CachingProvider) Fetch(ctx context.Context, req FetchRequest) (FetchResult, error) {
	key := cacheKey(c.inner.Name(), req)
	if hit, ok := c.cache.Get(key); ok {
		return hit, nil
	}
	res, err := c.inner.Fetch(ctx, req)
	if err != nil {
		return res, err
	}
	if len(res.People) == 0 && len(res.Companies) == 0 {
		return res, nil // don't cache an empty (possibly throttled) response
	}
	c.cache.Set(key, res)
	return res, nil
}

// cacheKey is a stable hash of provider name + capability + the ICP, so the same
// query always maps to the same entry and a different query never collides.
func cacheKey(name string, req FetchRequest) string {
	payload, _ := json.Marshal(struct {
		Name string     `json:"n"`
		Cap  Capability `json:"c"`
		ICP  ICP        `json:"i"`
	}{name, req.Capability, req.ICP})
	sum := sha256.Sum256(payload)
	return name + "-" + string(req.Capability) + "-" + hex.EncodeToString(sum[:8])
}

// --- DiskCache: a simple TTL'd JSON-file cache (survives process restarts) ---

// DiskCache stores each entry as one JSON file under Dir. It is concurrency-safe
// and expires entries older than TTL. On a serverless host with an ephemeral
// filesystem it degrades to a per-invocation cache, which still de-dupes the
// fan-out within a single run; point Dir at a persistent volume for cross-run
// reuse.
type DiskCache struct {
	Dir string
	TTL time.Duration
	mu  sync.Mutex
}

type diskEntry struct {
	StoredAt time.Time   `json:"stored_at"`
	Value    FetchResult `json:"value"`
}

// NewDiskCache creates a disk cache, creating Dir if needed. A zero/blank dir or
// non-positive TTL returns nil (caching disabled), so callers can pass env
// values through directly.
func NewDiskCache(dir string, ttl time.Duration) *DiskCache {
	if dir == "" || ttl <= 0 {
		return nil
	}
	_ = os.MkdirAll(dir, 0o755)
	return &DiskCache{Dir: dir, TTL: ttl}
}

func (d *DiskCache) path(key string) string {
	return filepath.Join(d.Dir, key+".json")
}

// Get returns the cached value when present and unexpired.
func (d *DiskCache) Get(key string) (FetchResult, bool) {
	if d == nil {
		return FetchResult{}, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	raw, err := os.ReadFile(d.path(key))
	if err != nil {
		return FetchResult{}, false
	}
	var e diskEntry
	if err := json.Unmarshal(raw, &e); err != nil {
		return FetchResult{}, false
	}
	if time.Since(e.StoredAt) > d.TTL {
		_ = os.Remove(d.path(key)) // expired - evict
		return FetchResult{}, false
	}
	return e.Value, true
}

// Set writes the value with the current timestamp.
func (d *DiskCache) Set(key string, val FetchResult) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	raw, err := json.Marshal(diskEntry{StoredAt: time.Now(), Value: val})
	if err != nil {
		return
	}
	_ = os.WriteFile(d.path(key), raw, 0o644)
}
