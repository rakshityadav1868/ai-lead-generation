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
	// KindICPMatch is a strong title+company ICP fit found while scanning for
	// intent (e.g. CRO at Cresta) when the role is NOT inside the 90d window.
	// We still promote as a lead - label is "Matches your ICP", not job-change.
	KindICPMatch = "icp_match"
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
	// CompanyLinkedInURL is the employer company page (for global classification id).
	CompanyLinkedInURL string
	// CompanyDescription / About paragraph used for buyer-side classification.
	CompanyDescription string
	// CompanyIndustry is the source industry label (not used as classification itself).
	CompanyIndustry string
	// PhotoURL is optional LinkedIn profile photo (media.licdn.com) for Contacts UI.
	PhotoURL    string
	SourceURL   string
	TextSnippet string
	ICPMatch    bool
	ObservedAt  time.Time
	CreatedAt   time.Time
	// Email is optional (Clay enrichment / webhook). Written to person_contacts
	// when promoting a warm lead; not required for LinkedIn-only contacts.
	Email string
	// SourceTags are extra people.sources labels (e.g. "clay").
	SourceTags []string

	// FitScore is an externally computed 0-100 fit judgement (the Unipile
	// engine's LLM score). When > 0 it replaces the ScoreWarmLead heuristic on
	// the warm-lead write, so a real scored verdict is never overwritten by a
	// keyword guess. Zero means "no external score — use the heuristic".
	FitScore int
	// ScoreReasons are the concrete reasons behind FitScore, shown as the
	// lead's confidence reasons. Ignored when FitScore is 0.
	ScoreReasons []string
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
	// ICPLocations are campaign countries/regions (e.g. United States). Used as
	// LinkedIn geoUrn filters + write-time location gate so cookie-local
	// suggestions (India) never become warm leads.
	ICPLocations []string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Priority returns a sort key (lower = higher priority). Unknown kinds sort last.
// Strategic job-change (≤150d) is the highest-value intent for ICP buyers.
func Priority(kind string) int {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindJobChange:
		return 0 // #1 strategic window ≤150d (profile-verified)
	case KindHiring:
		return 1 // #2 hiring POST proof
	case KindCompetitorEngagement:
		return 2 // #3 comment on competitor post
	case KindPainPost:
		return 3 // #4 real pain post
	case KindFunding:
		return 4 // #5 funding language post
	case KindICPMatch:
		return 5 // strong ICP without recent-change proof
	default:
		return 99
	}
}

// JobKindPriority ranks watcher_jobs for claim order (lower = claim first).
// User priority: 1) job_change  2) hiring ICP roles  3) competitor engagement
// then pain / funding as lower volume.
func JobKindPriority(jobKind string) int {
	switch strings.ToLower(strings.TrimSpace(jobKind)) {
	case JobJobChange:
		return 0
	case JobHiring:
		return 1
	case JobCompetitorPosts:
		return 2
	case JobPainKeywords:
		return 3
	case JobFunding:
		return 4
	default:
		return 50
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
