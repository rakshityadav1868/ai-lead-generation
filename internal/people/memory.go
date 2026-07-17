package people

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// memoryEntry remembers one company's people discovery.
type memoryEntry struct {
	CompanyID     string    `json:"company_id"`
	Fingerprint   string    `json:"fingerprint"`
	DiscoveredAt  time.Time `json:"discovered_at"`
	PeopleCount   int       `json:"people_count"`
	ArtifactPath  string    `json:"artifact_path"`
	ParserVersion string    `json:"parser_version"`
}

// memoryFile is the on-disk shape: a version tag plus the per-company entries.
// The version tag is how the cache invalidates itself on a schema/parser bump.
type memoryFile struct {
	Version string                 `json:"version"`
	Entries map[string]memoryEntry `json:"entries"`
}

// Memory is the persistent people-discovery state: the engine never repeats a
// company whose fingerprint is unchanged within the TTL. It mirrors the
// contacts engine's memory so the two stages behave identically, and adds cache
// versioning + per-person incremental merge.
type Memory struct {
	mu       sync.Mutex
	stateDir string
	Entries  map[string]memoryEntry `json:"entries"`
}

// LoadMemory opens (or initializes) the memory store rooted at stateDir. When
// the on-disk cache was written under a different CacheVersion (or is a legacy
// unversioned file), it is discarded - cache invalidation on upgrade - so a
// schema change never serves stale-shaped artifacts.
func LoadMemory(stateDir string) *Memory {
	m := &Memory{stateDir: stateDir, Entries: make(map[string]memoryEntry)}
	data, err := os.ReadFile(filepath.Join(stateDir, "memory.json"))
	if err != nil {
		return m
	}
	var file memoryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return m // unreadable → start clean
	}
	if file.Version != CacheVersion || file.Entries == nil {
		return m // version mismatch / legacy → invalidate
	}
	m.Entries = file.Entries
	return m
}

// Save persists the memory store under the current CacheVersion.
func (m *Memory) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(m.stateDir, 0755); err != nil {
		return fmt.Errorf("people: creating state dir: %w", err)
	}
	data, err := json.MarshalIndent(memoryFile{Version: CacheVersion, Entries: m.Entries}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.stateDir, "memory.json"), data, 0644)
}

// Fingerprint identifies the inputs of one company's discovery.
func Fingerprint(in CompanyInput) string {
	h := sha1.Sum([]byte(in.CompanyID + "|" + strings.ToLower(strings.TrimSpace(in.Website))))
	return hex.EncodeToString(h[:])
}

// Lookup returns the remembered result when it is still fresh. A result is stale
// (cache miss) when: the fingerprint changed (inputs differ), the TTL elapsed, or
// it was produced by a different ParserVersion - so a parser upgrade forces a
// re-discovery even within the TTL.
func (m *Memory) Lookup(in CompanyInput, ttl time.Duration, now time.Time) (CompanyPeople, bool) {
	m.mu.Lock()
	entry, ok := m.Entries[in.CompanyID]
	m.mu.Unlock()
	if !ok || entry.Fingerprint != Fingerprint(in) {
		return CompanyPeople{}, false
	}
	if entry.ParserVersion != ParserVersion {
		return CompanyPeople{}, false // parser changed → stale
	}
	if ttl > 0 && now.Sub(entry.DiscoveredAt) > ttl {
		return CompanyPeople{}, false
	}
	cp, ok := m.readArtifact(entry.ArtifactPath)
	if !ok {
		return CompanyPeople{}, false
	}
	cp.FromMemory = true
	return cp, true
}

// LoadArtifact returns a company's last persisted people result regardless of
// freshness or fingerprint - used by the incremental merge so a re-discovery
// preserves confirmed people (stable IDs + CreatedAt) and only inserts the
// delta. Returns ok=false when nothing was cached.
func (m *Memory) LoadArtifact(companyID string) (CompanyPeople, bool) {
	m.mu.Lock()
	entry, ok := m.Entries[companyID]
	m.mu.Unlock()
	if !ok {
		return CompanyPeople{}, false
	}
	return m.readArtifact(entry.ArtifactPath)
}

func (m *Memory) readArtifact(path string) (CompanyPeople, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CompanyPeople{}, false
	}
	var cp CompanyPeople
	if err := json.Unmarshal(data, &cp); err != nil {
		return CompanyPeople{}, false
	}
	return cp, true
}

// Record persists one company's result and indexes it in memory.
func (m *Memory) Record(in CompanyInput, cp CompanyPeople) error {
	dir := filepath.Join(m.stateDir, "companies")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("people: creating companies dir: %w", err)
	}
	path := filepath.Join(dir, sanitize(in.CompanyID)+".json")
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}

	m.mu.Lock()
	m.Entries[in.CompanyID] = memoryEntry{
		CompanyID:     in.CompanyID,
		Fingerprint:   Fingerprint(in),
		DiscoveredAt:  cp.DiscoveredAt,
		PeopleCount:   len(cp.People),
		ArtifactPath:  path,
		ParserVersion: ParserVersion,
	}
	m.mu.Unlock()
	return nil
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}
