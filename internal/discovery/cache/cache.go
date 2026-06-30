// Package cache provides a 24-hour TTL file-based cache for search results.
package cache

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type CacheEntry struct {
	Results   []search.Result `json:"results"`
	Timestamp time.Time       `json:"timestamp"`
}

type FileCache struct {
	filePath string
	ttl      time.Duration
	mu       sync.RWMutex
	entries  map[string]CacheEntry
}

// New creates a new FileCache. If the file exists, it loads entries.
func New(filePath string, ttl time.Duration) *FileCache {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	fc := &FileCache{
		filePath: filePath,
		ttl:      ttl,
		entries:  make(map[string]CacheEntry),
	}
	_ = fc.load()
	return fc
}

// Get retrieves results for a query if it exists and hasn't expired.
func (fc *FileCache) Get(query string) ([]search.Result, bool) {
	fc.mu.RLock()
	defer fc.mu.RUnlock()

	entry, ok := fc.entries[query]
	if !ok {
		return nil, false
	}

	if time.Since(entry.Timestamp) > fc.ttl {
		return nil, false
	}

	return entry.Results, true
}

// Set stores results for a query and saves the cache to disk.
func (fc *FileCache) Set(query string, results []search.Result) error {
	fc.mu.Lock()
	defer fc.mu.Unlock()

	fc.entries[query] = CacheEntry{
		Results:   results,
		Timestamp: time.Now().UTC(),
	}

	return fc.save()
}

func (fc *FileCache) load() error {
	fc.mu.Lock()
	defer fc.mu.Unlock()

	bytes, err := os.ReadFile(fc.filePath)
	if err != nil {
		return err
	}

	var loaded map[string]CacheEntry
	if err := json.Unmarshal(bytes, &loaded); err != nil {
		return err
	}

	fc.entries = loaded
	return nil
}

func (fc *FileCache) save() error {
	bytes, err := json.MarshalIndent(fc.entries, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(fc.filePath, bytes, 0644)
}
