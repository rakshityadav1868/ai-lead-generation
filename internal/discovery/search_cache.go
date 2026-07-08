package discovery

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// searchResultCache provides a persistent, file-backed cache for LinkedIn search results.
// Cache keys are derived from (query, searchType, maxPages) so that changing any parameter
// correctly misses the cache. The cache is safe for concurrent reads and writes.
//
// Cache files are stored as <cacheDir>/<sha256key>.json. Callers can clear the cache by
// removing the directory. The cache is intentionally write-through (no TTL eviction) — it
// is designed to be cleared between major strategy changes rather than being time-bounded.
type searchResultCache struct {
	dir string
	mu  sync.RWMutex
	mem map[string][]types.DiscoveredURL // hot in-memory layer
}

func newSearchResultCache(dir string) *searchResultCache {
	if dir == "" {
		dir = ".discovery/search_cache"
	}
	_ = os.MkdirAll(dir, 0755)
	return &searchResultCache{
		dir: dir,
		mem: make(map[string][]types.DiscoveredURL),
	}
}

// cacheKey returns a deterministic, filesystem-safe key for a given query+type+pages tuple.
func (c *searchResultCache) cacheKey(query, searchType string, maxPages int) string {
	raw := fmt.Sprintf("%s|%s|%d", query, searchType, maxPages)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
}

// Get looks up cached URLs. Returns (urls, true) on a hit; (nil, false) on a miss.
func (c *searchResultCache) Get(query, searchType string, maxPages int) ([]types.DiscoveredURL, bool) {
	key := c.cacheKey(query, searchType, maxPages)

	// Hot path: in-memory
	c.mu.RLock()
	if urls, ok := c.mem[key]; ok {
		c.mu.RUnlock()
		return urls, true
	}
	c.mu.RUnlock()

	// Cold path: disk
	data, err := os.ReadFile(filepath.Join(c.dir, key+".json"))
	if err != nil {
		return nil, false
	}
	var urls []types.DiscoveredURL
	if err := json.Unmarshal(data, &urls); err != nil {
		return nil, false
	}

	// Populate in-memory layer
	c.mu.Lock()
	c.mem[key] = urls
	c.mu.Unlock()

	return urls, true
}

// Set stores URLs in both the in-memory layer and on disk.
func (c *searchResultCache) Set(query, searchType string, maxPages int, urls []types.DiscoveredURL) {
	key := c.cacheKey(query, searchType, maxPages)

	data, err := json.Marshal(urls)
	if err != nil {
		return
	}

	c.mu.Lock()
	c.mem[key] = urls
	c.mu.Unlock()

	_ = os.WriteFile(filepath.Join(c.dir, key+".json"), data, 0644)
}
