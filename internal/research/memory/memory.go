// Package memory is the Research Memory: the engine never repeats work it did
// recently. Verdicts are remembered per (company, discovery fingerprint, ICP
// hash) with per-verdict-class TTLs; full reports are persisted alongside.
package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// Entry is what memory remembers about one researched company.
type Entry struct {
	CompanyID            string                   `json:"company_id"`
	Verdict              research.ResearchVerdict `json:"verdict"`
	ICPHash              string                   `json:"icp_hash"`
	DiscoveryFingerprint string                   `json:"discovery_fingerprint"`
	ResearchedAt         time.Time                `json:"researched_at"`
	ReportPath           string                   `json:"report_path"`
}

// TTLs configures freshness per verdict class.
type TTLs struct {
	Rejected     time.Duration
	Insufficient time.Duration
	Approved     time.Duration
}

// Memory is the persistent research state store.
type Memory struct {
	mu      sync.Mutex
	dir     string
	Entries map[string]Entry `json:"entries"`
}

// Load opens (or initializes) the memory store rooted at stateDir.
func Load(stateDir string) *Memory {
	m := &Memory{dir: stateDir, Entries: make(map[string]Entry)}
	data, err := os.ReadFile(filepath.Join(stateDir, "memory.json"))
	if err != nil {
		return m
	}
	var loaded struct {
		Entries map[string]Entry `json:"entries"`
	}
	if err := json.Unmarshal(data, &loaded); err == nil && loaded.Entries != nil {
		m.Entries = loaded.Entries
	}
	return m
}

// Save persists the memory store.
func (m *Memory) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(m.dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(struct {
		Entries map[string]Entry `json:"entries"`
	}{m.Entries}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.dir, "memory.json"), data, 0644)
}

// Lookup returns the remembered entry when it is still fresh:
// the discovery fingerprint is unchanged, the ICP hash is unchanged, and the
// verdict is within its class TTL. Anything else means: research again.
func (m *Memory) Lookup(companyID, discoveryFingerprint, icpHash string, ttls TTLs, now time.Time) (Entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.Entries[companyID]
	if !ok {
		return Entry{}, false
	}
	if entry.ICPHash != icpHash {
		return Entry{}, false // the definition of "good" changed — re-open
	}
	if discoveryFingerprint != "" && entry.DiscoveryFingerprint != "" && entry.DiscoveryFingerprint != discoveryFingerprint {
		return Entry{}, false // the company changed upstream — re-open
	}
	var ttl time.Duration
	switch entry.Verdict.Verdict {
	case research.VerdictApproved:
		ttl = ttls.Approved
	case research.VerdictInsufficient:
		ttl = ttls.Insufficient
	case research.VerdictErrored:
		return Entry{}, false // errors are always retried
	default:
		ttl = ttls.Rejected
	}
	if ttl > 0 && now.Sub(entry.ResearchedAt) > ttl {
		return Entry{}, false
	}
	return entry, true
}

// Record stores a finalized verdict + report and appends the crash-safe journal line.
func (m *Memory) Record(r research.ResearchReport, discoveryFingerprint string) error {
	reportPath := filepath.Join(m.dir, "reports", sanitize(r.CompanyID)+".json")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0755); err != nil {
		return err
	}
	reportData, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(reportPath, reportData, 0644); err != nil {
		return err
	}

	entry := Entry{
		CompanyID:            r.CompanyID,
		Verdict:              r.Verdict,
		ICPHash:              r.Verdict.ICPHash,
		DiscoveryFingerprint: discoveryFingerprint,
		ResearchedAt:         r.Verdict.ResearchedAt,
		ReportPath:           reportPath,
	}

	m.mu.Lock()
	m.Entries[r.CompanyID] = entry
	m.mu.Unlock()

	return m.appendJournal(entry)
}

// LoadReport reads a persisted report back from disk.
func (m *Memory) LoadReport(entry Entry) (research.ResearchReport, error) {
	var r research.ResearchReport
	data, err := os.ReadFile(entry.ReportPath)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(data, &r)
	return r, err
}

// appendJournal writes one JSON line per finalized company. The journal is
// append-only and crash-safe: a crash loses at most in-flight companies.
func (m *Memory) appendJournal(entry Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(m.dir, "journal.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, string(line))
	return err
}

// RunMetadata summarizes one research run for runs.json.
type RunMetadata struct {
	RunID        string        `json:"run_id"`
	Started      time.Time     `json:"started"`
	Finished     time.Time     `json:"finished"`
	Admitted     int           `json:"admitted"`
	MemoryHits   int           `json:"memory_hits"`
	Researched   int           `json:"researched"`
	Approved     int           `json:"approved"`
	Rejected     int           `json:"rejected"`
	Insufficient int           `json:"insufficient"`
	Errored      int           `json:"errored"`
	LLMCalls     int           `json:"llm_calls"`
	LLMCost      float64       `json:"llm_cost"`
	Runtime      time.Duration `json:"runtime"`
}

// AppendRun appends run metadata to runs.json.
func (m *Memory) AppendRun(meta RunMetadata) error {
	path := filepath.Join(m.dir, "runs.json")
	var runs []RunMetadata
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &runs)
	}
	runs = append(runs, meta)
	data, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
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
