// Package unipileengine is the Omentir-parity discovery engine on top of the
// Unipile client. It builds a rotating queue of discovery sources, collects
// candidates within hard limits, ranks them by title fit + signal strength, and
// runs each through a safety-ordered funnel (location pre-check → enrichment cap
// → enrich → anonymized drop → post-enrich location → LLM score → qualified
// gate) before saving qualified leads. Nothing here does outbound.
//
// The engine owns orchestration only; LinkedIn communication is entirely the
// Unipile client's job, exactly as Omentir delegates to Unipile.
package unipileengine

import "time"

// Limits is the single source of truth for every hard limit in the discovery
// run. Values mirror Omentir's engine. Setup vs full-run counts let the first
// (onboarding) pass stay cheap while a full run casts wider.
type Limits struct {
	// RunWindow bounds a single engine run; collection/funnel stop when it elapses.
	RunWindow time.Duration

	// Source-queue sizing.
	TitleSearchesSetup   int
	TitleSearchesFull    int
	KeywordSearchesSetup int
	KeywordSearchesFull  int

	// Per-source collection.
	ProfilesPerTitle   int
	ProfilesPerKeyword int
	PostsPerKeyword    int
	PostsPerSourceURL  int
	CommentsPerPost    int
	ReactionsPerPost   int

	// Deep-paging ceilings (a mature agent keeps finding new people).
	DeepPageMaxResults int
	DeepPageMaxPages   int

	// Account-safety + output caps.
	EnrichmentsPerRun  int // live profile views per run — the account-safety cap
	DailyQualifiedCap  int
	QualifiedThreshold int // score gate (0-100)

	// Ranking bonuses.
	PriorityTitleBonus    int // added when the title matches the target function
	PriorityLocationBonus int // added when the location is already visibly in-region
	MultiSignalBonus      int // added per extra signal beyond the first
}

// DefaultLimits returns the canonical Omentir limits.
func DefaultLimits() Limits {
	return Limits{
		RunWindow: 15 * time.Minute,

		TitleSearchesSetup:   6,
		TitleSearchesFull:    12,
		KeywordSearchesSetup: 6,
		KeywordSearchesFull:  16,

		ProfilesPerTitle:   25,
		ProfilesPerKeyword: 40,
		PostsPerKeyword:    4,
		PostsPerSourceURL:  5,
		CommentsPerPost:    25,
		ReactionsPerPost:   25,

		DeepPageMaxResults: 250,
		DeepPageMaxPages:   5,

		// 50, not the 75 daily cap: every enrichment is a live profile view
		// drawn from the same per-account daily budget that outbound and inbox
		// loads spend. Capping the engine below the full budget stops a
		// high-candidate run from starving those. Candidates past the cap are
		// skipped (not scored) — this is why candidates are ranked first, so the
		// scarce budget lands on the highest-priority people. Matches Omentir's
		// DEFAULT_MAX_ENRICHMENTS_PER_RUN.
		EnrichmentsPerRun:  50,
		DailyQualifiedCap:  75,
		QualifiedThreshold: 65,

		PriorityTitleBonus:    5,
		PriorityLocationBonus: 4,
		MultiSignalBonus:      2,
	}
}

// SignalType classifies where a candidate signal came from. Its weight feeds the
// priority score.
type SignalType string

const (
	SignalProfileSearch SignalType = "profile_search"
	SignalKeywordSearch SignalType = "keyword_search"
	SignalPostComment   SignalType = "post_comment"
	SignalPostReaction  SignalType = "post_reaction"
)

// Weight is the priority contribution of a signal: a comment (someone wrote
// something) outranks a search hit, which outranks a passive reaction.
func (s SignalType) Weight() int {
	switch s {
	case SignalPostComment:
		return 3
	case SignalProfileSearch, SignalKeywordSearch:
		return 2
	case SignalPostReaction:
		return 1
	default:
		return 0
	}
}
