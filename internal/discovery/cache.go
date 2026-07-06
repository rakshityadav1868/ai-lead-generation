package discovery

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type CachedPage struct {
	Page     types.RawPage `json:"page"`
	CachedAt time.Time     `json:"cached_at"`
}

type CachedMention struct {
	ResolvedURL string    `json:"resolved_url"`
	CachedAt    time.Time `json:"cached_at"`
}

type DiscoveryCache struct {
	mu        sync.RWMutex
	filePath  string
	ttl       time.Duration
	Pages     map[string]CachedPage    `json:"pages"`
	Mentions  map[string]CachedMention `json:"mentions"`
	dirty     bool
}

func NewDiscoveryCache(filePath string, ttl time.Duration) *DiscoveryCache {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	cache := &DiscoveryCache{
		filePath: filePath,
		ttl:      ttl,
		Pages:    make(map[string]CachedPage),
		Mentions: make(map[string]CachedMention),
	}
	_ = cache.load()
	return cache
}

func (c *DiscoveryCache) load() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.filePath == "" {
		return nil
	}
	data, err := os.ReadFile(c.filePath)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, c)
}

func (c *DiscoveryCache) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.filePath == "" || !c.dirty {
		return nil
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	err = os.WriteFile(c.filePath, data, 0644)
	if err == nil {
		c.dirty = false
	}
	return err
}

func (c *DiscoveryCache) GetPage(url string) (*types.RawPage, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cached, ok := c.Pages[url]
	if !ok {
		return nil, false
	}
	if time.Since(cached.CachedAt) > c.ttl {
		return nil, false
	}
	return &cached.Page, true
}

func (c *DiscoveryCache) SetPage(url string, page *types.RawPage) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.Pages[url] = CachedPage{
		Page:     *page,
		CachedAt: time.Now(),
	}
	c.dirty = true
}

func (c *DiscoveryCache) GetMention(name string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cached, ok := c.Mentions[name]
	if !ok {
		return "", false
	}
	if time.Since(cached.CachedAt) > c.ttl {
		return "", false
	}
	return cached.ResolvedURL, true
}

func (c *DiscoveryCache) SetMention(name, resolvedURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.Mentions[name] = CachedMention{
		ResolvedURL: resolvedURL,
		CachedAt:    time.Now(),
	}
	c.dirty = true
}
