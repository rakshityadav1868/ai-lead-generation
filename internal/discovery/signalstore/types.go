// Package signalstore holds the Signal Store types, pure ranking/ICP helpers,
// and an in-memory repository used by unit tests and dry-run watchers.
// Postgres persistence lives in internal/store (InsertSignal / ListSignals…).
package signalstore

import (
	"strings"
	"time"
)

// Signal kinds written by the Watcher and ranked for the Agent feed.
const (
	KindCompetitorEngagement = "competitor_engagement"
	KindHiring               = "hiring"
	KindJobChange            = "job_change"
	KindPainPost             = "pain_post"
	KindFunding              = "funding"
)

// Job kinds registered at launch for the always-on Watcher.
const (
	JobCompetitorPosts = "competitor_posts"
	JobPainKeywords    = "pain_keywords"
	JobHiring          = "hiring"
	JobJobChange       = "job_change"
	JobFunding         = "funding"
)

// Job statuses.
const (
	StatusPending = "pending"
	StatusActive  = "active"
	StatusPaused  = "paused"
	StatusDone    = "done"
)

// Signal is one intent finding in the store.
type Signal struct {
	ID                string
	CampaignID        string
	SignalKind        string
	PersonLinkedInURL string
	PersonName        string
	PersonTitle       string
	CompanyDomain     string
	CompanyName       string
	SourceURL         string
	TextSnippet       string
	ICPMatch          bool
	ObservedAt        time.Time
	CreatedAt         time.Time
}

// WatcherJob is one poll target for the Watcher.
type WatcherJob struct {
	ID            string
	CampaignID    string
	JobKind       string
	TargetURL     string
	TargetKeyword string
	Status        string
	LastPolledAt  *time.Time
	// ICPTitles / ICPSeniorities travel with the job so write-time matching
	// does not need a separate campaign join in pure unit tests.
	ICPTitles      []string
	ICPSeniorities []string
	ICPIndustries  []string
	ICPSizes       []string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Priority returns a sort key (lower = higher priority). Unknown kinds sort last.
func Priority(kind string) int {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindCompetitorEngagement:
		return 1
	case KindHiring, KindJobChange, KindPainPost:
		return 2
	case KindFunding:
		return 3
	default:
		return 99
	}
}

// SortSignalsByPriority orders signals for the Agent feed: priority then
// observed_at descending (newest within a tier first).
func SortSignalsByPriority(in []Signal) []Signal {
	out := make([]Signal, len(in))
	copy(out, in)
	// Stable-ish insertion sort is fine for feed-sized slices and keeps deps zero.
	for i := 1; i < len(out); i++ {
		j := i
		for j > 0 {
			a, b := out[j-1], out[j]
			pa, pb := Priority(a.SignalKind), Priority(b.SignalKind)
			if pa < pb || (pa == pb && !a.ObservedAt.Before(b.ObservedAt)) {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
			j--
		}
	}
	return out
}
