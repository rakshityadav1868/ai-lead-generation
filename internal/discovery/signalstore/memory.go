package signalstore

import (
	"context"
	"crypto/rand"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Memory is an in-process Signal Store used by unit tests and dry-run watchers.
// It implements the same behaviors as the Postgres path: insert, icp filter,
// job claim, without requiring a live database.
type Memory struct {
	mu       sync.Mutex
	signals  map[string]Signal
	jobs     map[string]WatcherJob
	warmURLs map[string]struct{} // campaignID|linkedinURL already promoted (unique count)
}

// NewMemory builds an empty store.
func NewMemory() *Memory {
	return &Memory{
		signals:  make(map[string]Signal),
		jobs:     make(map[string]WatcherJob),
		warmURLs: make(map[string]struct{}),
	}
}

// InsertSignal writes a signal row. If ID is empty, one is generated.
// Dedupes on (campaign, kind, person URL, source URL) when person URL is set.
func (m *Memory) InsertSignal(ctx context.Context, s Signal) (Signal, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC()
	if s.ID == "" {
		s.ID = newID()
	}
	if s.ObservedAt.IsZero() {
		s.ObservedAt = now
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = now
	}
	if s.PersonLinkedInURL != "" {
		for _, existing := range m.signals {
			if existing.CampaignID == s.CampaignID &&
				existing.SignalKind == s.SignalKind &&
				existing.PersonLinkedInURL == s.PersonLinkedInURL &&
				existing.SourceURL == s.SourceURL {
				return existing, nil
			}
		}
	}
	m.signals[s.ID] = s
	return s, nil
}

// ListSignals returns signals for a campaign. When onlyICPMatch is true, only
// rows with ICPMatch=true are returned. Results are priority-sorted.
func (m *Memory) ListSignals(ctx context.Context, campaignID string, onlyICPMatch bool) ([]Signal, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()

	var out []Signal
	for _, s := range m.signals {
		if campaignID != "" && s.CampaignID != campaignID {
			continue
		}
		if onlyICPMatch && !s.ICPMatch {
			continue
		}
		out = append(out, s)
	}
	return SortSignalsByPriority(out), nil
}

// InsertJob registers a watcher job.
func (m *Memory) InsertJob(ctx context.Context, j WatcherJob) (WatcherJob, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC()
	if j.ID == "" {
		j.ID = newID()
	}
	if j.Status == "" {
		j.Status = StatusPending
	}
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	j.UpdatedAt = now
	m.jobs[j.ID] = j
	return j, nil
}

// ClaimJobs returns up to limit jobs that are pending/active and due for a poll,
// marking them active and stamping last_polled_at. campaignID scopes when non-empty.
func (m *Memory) ClaimJobs(ctx context.Context, limit int, staleAfter time.Duration, campaignID string) ([]WatcherJob, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()

	if limit <= 0 {
		limit = 10
	}
	now := time.Now().UTC()
	type pair struct {
		id string
		j  WatcherJob
	}
	var candidates []pair
	for id, j := range m.jobs {
		if j.Status != StatusPending && j.Status != StatusActive {
			continue
		}
		if campaignID != "" && j.CampaignID != campaignID {
			continue
		}
		if j.LastPolledAt != nil && now.Sub(*j.LastPolledAt) < staleAfter {
			continue
		}
		candidates = append(candidates, pair{id, j})
	}
	sort.Slice(candidates, func(i, k int) bool {
		a, b := candidates[i].j, candidates[k].j
		// Strategic window first: job_change always before other kinds when due.
		pa, pb := JobKindPriority(a.JobKind), JobKindPriority(b.JobKind)
		if pa != pb {
			return pa < pb
		}
		// Within kind: fair rotation (never-polled, then oldest poll).
		if a.LastPolledAt == nil && b.LastPolledAt != nil {
			return true
		}
		if a.LastPolledAt != nil && b.LastPolledAt == nil {
			return false
		}
		if a.LastPolledAt != nil && b.LastPolledAt != nil {
			if !a.LastPolledAt.Equal(*b.LastPolledAt) {
				return a.LastPolledAt.Before(*b.LastPolledAt)
			}
		}
		return a.CreatedAt.Before(b.CreatedAt)
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	out := make([]WatcherJob, 0, len(candidates))
	for _, c := range candidates {
		j := c.j
		j.Status = StatusActive
		t := now
		j.LastPolledAt = &t
		j.UpdatedAt = now
		m.jobs[c.id] = j
		out = append(out, j)
	}
	return out, nil
}

// ReleaseJob clears last_polled_at so the job is claimable again immediately.
func (m *Memory) ReleaseJob(ctx context.Context, jobID string) error {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[jobID]
	if !ok {
		return nil
	}
	j.LastPolledAt = nil
	j.Status = StatusPending
	j.UpdatedAt = time.Now().UTC()
	m.jobs[jobID] = j
	return nil
}

// ListJobs returns all jobs for a campaign.
func (m *Memory) ListJobs(ctx context.Context, campaignID string) ([]WatcherJob, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []WatcherJob
	for _, j := range m.jobs {
		if campaignID != "" && j.CampaignID != campaignID {
			continue
		}
		out = append(out, j)
	}
	return out, nil
}

// PromoteWarmLead records unique warm leads for batch counting in tests.
// isNew is true only the first time a (campaign, linkedin URL) is promoted.
func (m *Memory) PromoteWarmLead(ctx context.Context, s Signal) (bool, error) {
	_ = ctx
	if !s.ICPMatch {
		return false, nil
	}
	key := s.CampaignID + "|" + strings.ToLower(strings.TrimSpace(s.PersonLinkedInURL))
	if key == s.CampaignID+"|" {
		key = s.CampaignID + "|name:" + strings.ToLower(strings.TrimSpace(s.PersonName))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.warmURLs == nil {
		m.warmURLs = make(map[string]struct{})
	}
	if _, ok := m.warmURLs[key]; ok {
		return false, nil
	}
	m.warmURLs[key] = struct{}{}
	return true, nil
}

// KnownWarmLinkedInURLs returns already-promoted profile URLs for a campaign.
func (m *Memory) KnownWarmLinkedInURLs(ctx context.Context, campaignID string) (map[string]struct{}, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]struct{})
	prefix := campaignID + "|"
	for k := range m.warmURLs {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		u := strings.TrimPrefix(k, prefix)
		if strings.HasPrefix(u, "name:") || u == "" {
			continue
		}
		out[strings.ToLower(u)] = struct{}{}
	}
	return out, nil
}

// CountWarmLeads returns unique promoted warm profiles (optionally per campaign).
func (m *Memory) CountWarmLeads(ctx context.Context, campaignID string) (int, error) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	if campaignID == "" {
		return len(m.warmURLs), nil
	}
	n := 0
	prefix := campaignID + "|"
	for k := range m.warmURLs {
		if strings.HasPrefix(k, prefix) {
			n++
		}
	}
	return n, nil
}

// RegisterCampaignJobs seeds the standard job set for a campaign at launch.
func (m *Memory) RegisterCampaignJobs(ctx context.Context, campaignID string, competitorURLs, keywords []string, titles, seniorities []string) (int, error) {
	n := 0
	for _, u := range competitorURLs {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, err := m.InsertJob(ctx, WatcherJob{
			CampaignID:     campaignID,
			JobKind:        JobCompetitorPosts,
			TargetURL:      u,
			Status:         StatusPending,
			ICPTitles:      titles,
			ICPSeniorities: seniorities,
		}); err != nil {
			return n, err
		}
		n++
	}
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		if _, err := m.InsertJob(ctx, WatcherJob{
			CampaignID:     campaignID,
			JobKind:        JobPainKeywords,
			TargetKeyword:  kw,
			Status:         StatusPending,
			ICPTitles:      titles,
			ICPSeniorities: seniorities,
		}); err != nil {
			return n, err
		}
		n++
	}
	// Hiring + gated job_change + funding (all still require EvaluateBuyer at write time).
	for _, jk := range []struct {
		kind string
		kw   string
	}{
		{JobHiring, ""},
		{JobJobChange, "excited to join VP Sales OR Head of Sales OR CRO"},
		{JobFunding, "raised Series A OR Series B funding SaaS"},
	} {
		if _, err := m.InsertJob(ctx, WatcherJob{
			CampaignID:     campaignID,
			JobKind:        jk.kind,
			TargetKeyword:  jk.kw,
			Status:         StatusPending,
			ICPTitles:      titles,
			ICPSeniorities: seniorities,
		}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
