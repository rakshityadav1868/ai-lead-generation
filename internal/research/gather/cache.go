package gather

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// EvidenceCache persists gathered evidence per company and per URL so that
// re-research within the TTL never refetches. Evidence is the asset: cached
// records survive verdict changes and ICP changes.
type EvidenceCache struct {
	dir string
	ttl time.Duration
}

// NewEvidenceCache creates a cache rooted at <stateDir>/evidence.
func NewEvidenceCache(stateDir string, ttl time.Duration) *EvidenceCache {
	return &EvidenceCache{dir: filepath.Join(stateDir, "evidence"), ttl: ttl}
}

func (c *EvidenceCache) path(companyID, urlKey string) string {
	return filepath.Join(c.dir, sanitize(companyID), HashContent(urlKey)[:24]+".json")
}

// Get returns a cached record if present and fresh.
func (c *EvidenceCache) Get(companyID, urlKey string) (research.EvidenceRecord, bool) {
	data, err := os.ReadFile(c.path(companyID, urlKey))
	if err != nil {
		return research.EvidenceRecord{}, false
	}
	var rec research.EvidenceRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return research.EvidenceRecord{}, false
	}
	if c.ttl > 0 && time.Since(rec.RetrievedAt) > c.ttl {
		return research.EvidenceRecord{}, false
	}
	return rec, true
}

// Put persists a record. Failures are non-fatal (cache is an optimization).
func (c *EvidenceCache) Put(companyID, urlKey string, rec research.EvidenceRecord) {
	path := c.path(companyID, urlKey)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0644)
}

func sanitize(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
	}
	return string(out)
}
