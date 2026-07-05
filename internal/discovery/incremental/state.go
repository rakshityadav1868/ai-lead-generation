package incremental

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
)

type DiscoveryEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Query     string    `json:"query"`
	Source    string    `json:"source"`
	RunID     string    `json:"run_id"`
}

type CompanyState struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	LinkedInURL    string                 `json:"linkedin_url"`
	Website        string                 `json:"website"`
	DiscoveryDate  time.Time              `json:"discovery_date"`
	LastSeen       time.Time              `json:"last_seen"`
	LastUpdated    time.Time              `json:"last_updated"`
	DiscoveryCount int                    `json:"discovery_count"`
	LastQuery      string                 `json:"last_query"`
	Fingerprint    string                 `json:"fingerprint"`
	CompanyRecord  merge.CandidateCompany `json:"company_record"`
	Status         string                 `json:"status"` // NEW | UPDATED | UNCHANGED | STALE
	History        []DiscoveryEvent       `json:"history"`
}

type DiscoveryState struct {
	mu        sync.Mutex
	Companies map[string]CompanyState `json:"companies"`
}

func NewDiscoveryState() *DiscoveryState {
	return &DiscoveryState{
		Companies: make(map[string]CompanyState),
	}
}

func LoadDiscoveryState(path string) (*DiscoveryState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s DiscoveryState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Companies == nil {
		s.Companies = make(map[string]CompanyState)
	}
	return &s, nil
}

func (s *DiscoveryState) SaveToFile(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Dir(path)
	_ = os.MkdirAll(dir, 0755)

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (s *DiscoveryState) FindCompany(c merge.CandidateCompany) (CompanyState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if c.ID != "" {
		if state, ok := s.Companies[c.ID]; ok {
			return state, true
		}
	}

	// Lookup by property matches
	for _, state := range s.Companies {
		if matches(state.CompanyRecord, c) {
			return state, true
		}
	}

	return CompanyState{}, false
}

func (s *DiscoveryState) UpsertCompany(cState CompanyState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Companies[cState.ID] = cState
}

func (s *DiscoveryState) DetectStaleCompanies(now time.Time, maxAge time.Duration) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	staleCount := 0
	for id, state := range s.Companies {
		if state.Status == "STALE" {
			continue
		}
		if now.Sub(state.LastSeen) >= maxAge {
			state.Status = "STALE"
			s.Companies[id] = state
			staleCount++
		}
	}
	return staleCount
}

func matches(a, b merge.CandidateCompany) bool {
	if a.LinkedInURL != "" && b.LinkedInURL != "" {
		if normalizeURL(a.LinkedInURL) == normalizeURL(b.LinkedInURL) {
			return true
		}
	}
	domA := a.WebsiteDomain
	if domA == "" && a.Website != "" {
		domA = cleanDomain(a.Website)
	}
	domB := b.WebsiteDomain
	if domB == "" && b.Website != "" {
		domB = cleanDomain(b.Website)
	}
	if domA != "" && domB != "" {
		if domA == domB {
			return true
		}
	}
	if a.Name != "" && b.Name != "" {
		if normalizeName(a.Name) == normalizeName(b.Name) {
			return true
		}
	}
	return false
}

func cleanDomain(website string) string {
	if website == "" {
		return ""
	}
	d := strings.ToLower(strings.TrimSpace(website))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.Index(d, "/"); idx >= 0 {
		d = d[:idx]
	}
	return d
}

func normalizeURL(u string) string {
	return normalizer.NormalizeURL(u)
}

func normalizeName(name string) string {
	return merge.NormalizeName(name)
}
