package outreach

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store persists drafts under stateDir/drafts and keeps the approval audit
// trail. Draft files are the source of truth; the index is derived.
type Store struct {
	mu       sync.Mutex
	stateDir string
}

// NewStore opens (or initializes) the draft store.
func NewStore(stateDir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "drafts"), 0755); err != nil {
		return nil, fmt.Errorf("outreach: creating drafts dir: %w", err)
	}
	return &Store{stateDir: stateDir}, nil
}

// DraftID derives the stable identity of a (company, contact) pair.
func DraftID(companyID, contactName string) string {
	return sanitize(companyID) + "__" + sanitize(strings.ToLower(contactName))
}

func (s *Store) path(id string) string {
	return filepath.Join(s.stateDir, "drafts", sanitize(id)+".json")
}

// Exists reports whether a draft is already stored for the pair.
func (s *Store) Exists(id string) bool {
	_, err := os.Stat(s.path(id))
	return err == nil
}

// Put writes one draft.
func (s *Store) Put(d Draft) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(d.ID), data, 0644)
}

// Get loads one draft by ID.
func (s *Store) Get(id string) (Draft, error) {
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		return Draft{}, fmt.Errorf("outreach: draft %q not found: %w", id, err)
	}
	var d Draft
	if err := json.Unmarshal(data, &d); err != nil {
		return Draft{}, fmt.Errorf("outreach: draft %q unreadable: %w", id, err)
	}
	return d, nil
}

// List returns all stored drafts, sorted by company then contact.
func (s *Store) List() ([]Draft, error) {
	entries, err := os.ReadDir(filepath.Join(s.stateDir, "drafts"))
	if err != nil {
		return nil, err
	}
	var drafts []Draft
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.stateDir, "drafts", e.Name()))
		if err != nil {
			continue
		}
		var d Draft
		if err := json.Unmarshal(data, &d); err != nil {
			continue
		}
		drafts = append(drafts, d)
	}
	sort.Slice(drafts, func(i, j int) bool {
		if drafts[i].CompanyID != drafts[j].CompanyID {
			return drafts[i].CompanyID < drafts[j].CompanyID
		}
		return drafts[i].ContactName < drafts[j].ContactName
	})
	return drafts, nil
}

// Review records the human decision on a draft. Only pending drafts can be
// reviewed; the audit fields are always written.
func (s *Store) Review(id string, approve bool, note string) (Draft, error) {
	d, err := s.Get(id)
	if err != nil {
		return Draft{}, err
	}
	if d.Status != StatusPendingApproval {
		return Draft{}, fmt.Errorf("outreach: draft %q already reviewed (status %s)", id, d.Status)
	}
	if approve {
		d.Status = StatusApproved
	} else {
		d.Status = StatusRejected
	}
	d.ReviewedAt = time.Now().UTC()
	d.ReviewNote = note
	if err := s.Put(d); err != nil {
		return Draft{}, err
	}
	return d, nil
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
