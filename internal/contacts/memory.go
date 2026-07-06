package contacts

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

// memoryEntry remembers one company's contact discovery.
type memoryEntry struct {
	CompanyID    string    `json:"company_id"`
	Fingerprint  string    `json:"fingerprint"`
	DiscoveredAt time.Time `json:"discovered_at"`
	ContactCount int       `json:"contact_count"`
	ArtifactPath string    `json:"artifact_path"`
}

// Memory is the persistent contact-discovery state: the engine never repeats
// a company whose fingerprint is unchanged within the TTL.
type Memory struct {
	mu       sync.Mutex
	stateDir string
	Entries  map[string]memoryEntry `json:"entries"`
}

// LoadMemory opens (or initializes) the memory store rooted at stateDir.
func LoadMemory(stateDir string) *Memory {
	m := &Memory{stateDir: stateDir, Entries: make(map[string]memoryEntry)}
	data, err := os.ReadFile(filepath.Join(stateDir, "memory.json"))
	if err == nil {
		_ = json.Unmarshal(data, &m.Entries)
	}
	return m
}

// Save persists the memory store.
func (m *Memory) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(m.stateDir, 0755); err != nil {
		return fmt.Errorf("contacts: creating state dir: %w", err)
	}
	data, err := json.MarshalIndent(m.Entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.stateDir, "memory.json"), data, 0644)
}

// Fingerprint identifies the inputs of one company's discovery: same company
// + same website ⇒ same expected result within the TTL.
func Fingerprint(in CompanyInput) string {
	h := sha1.Sum([]byte(in.CompanyID + "|" + strings.ToLower(strings.TrimSpace(in.Website))))
	return hex.EncodeToString(h[:])
}

// Lookup returns the remembered result when it is still fresh.
func (m *Memory) Lookup(in CompanyInput, ttl time.Duration, now time.Time) (CompanyContacts, bool) {
	m.mu.Lock()
	entry, ok := m.Entries[in.CompanyID]
	m.mu.Unlock()
	if !ok || entry.Fingerprint != Fingerprint(in) {
		return CompanyContacts{}, false
	}
	if ttl > 0 && now.Sub(entry.DiscoveredAt) > ttl {
		return CompanyContacts{}, false
	}
	data, err := os.ReadFile(entry.ArtifactPath)
	if err != nil {
		return CompanyContacts{}, false
	}
	var cc CompanyContacts
	if err := json.Unmarshal(data, &cc); err != nil {
		return CompanyContacts{}, false
	}
	cc.FromMemory = true
	return cc, true
}

// Record persists one company's result and indexes it in memory.
func (m *Memory) Record(in CompanyInput, cc CompanyContacts) error {
	dir := filepath.Join(m.stateDir, "companies")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("contacts: creating companies dir: %w", err)
	}
	path := filepath.Join(dir, sanitize(in.CompanyID)+".json")
	data, err := json.MarshalIndent(cc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}

	m.mu.Lock()
	m.Entries[in.CompanyID] = memoryEntry{
		CompanyID:    in.CompanyID,
		Fingerprint:  Fingerprint(in),
		DiscoveredAt: cc.DiscoveredAt,
		ContactCount: len(cc.Contacts),
		ArtifactPath: path,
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
