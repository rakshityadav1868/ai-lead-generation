package unipileengine

import (
	"context"
	"log/slog"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
)

// ProductProfile is the product + ICP context the scorer needs to judge fit.
type ProductProfile struct {
	Name          string
	Description   string
	ICPSummary    string
	CompanyDomain string // the product company's own domain (its employees score 0)
	CompanyName   string
	// TargetTitles is the buyer-title list the scorer judges against. Set by the
	// engine from the plan; a lead whose title falls outside it is scored
	// deterministically rather than sent to the LLM.
	TargetTitles []string
}

// ScoreResult is the LLM scorer's verdict for one candidate.
type ScoreResult struct {
	Score      int      // 0-100
	Reasons    []string // short bullet reasons
	LeadReason string   // one-line why-this-lead summary
}

// Scorer scores an (enriched) candidate against the product/ICP (0-100). The
// real LLM implementation with the Omentir scoring bands lands in PR 6; the
// engine only depends on this interface so it stays testable.
type Scorer interface {
	Score(ctx context.Context, c Candidate, p ProductProfile) (ScoreResult, error)
}

// QualifiedLead is a candidate that passed the gate, ready to persist.
type QualifiedLead struct {
	Profile       unipile.Profile
	FitScore      int
	ScoreReasons  []string
	PrimarySignal SignalType
	LeadReason    string
}

// LeadSink persists a qualified lead into the agent's target group.
type LeadSink interface {
	Save(ctx context.Context, lead QualifiedLead) error
}

// CursorStore persists the source-queue rotation cursor (peopleEngineCursor) so
// the same query is not re-run first every run. A nil store disables rotation.
type CursorStore interface {
	Load(ctx context.Context) int
	Save(ctx context.Context, cursor int) error
}

// Plan is the resolved input for one engine run (produced by the planner).
type Plan struct {
	Titles         []string
	Keywords       []string // people-search phrases (also mined as posts)
	PostKeywords   []string // phrases specifically for post search → engagers
	CompetitorURLs []string
	FounderURLs    []string
	Locations      []string
	ExcludeKeys    map[string]struct{} // dedupe against the agent's existing group
	Product        ProductProfile
	FullRun        bool // false = cheaper setup pass, true = full run
}

// RunResult reports what a run did.
type RunResult struct {
	Sources   int
	Collected int
	// DroppedTitle counts candidates discarded on title before any budget was
	// spent on them.
	DroppedTitle int
	Enriched     int
	Qualified    int
	DroppedLoc   int // dropped on location (pre + post enrichment)
	DroppedAnon  int
	Rejected     int // scored below the gate
}

// Engine orchestrates a discovery run.
type Engine struct {
	client    *unipile.Client
	accountID string
	limits    Limits
	scorer    Scorer
	sink      LeadSink
	cursor    CursorStore
	log       *slog.Logger
}

// Option configures the Engine.
type Option func(*Engine)

func WithLimits(l Limits) Option           { return func(e *Engine) { e.limits = l } }
func WithScorer(s Scorer) Option           { return func(e *Engine) { e.scorer = s } }
func WithSink(s LeadSink) Option           { return func(e *Engine) { e.sink = s } }
func WithCursorStore(c CursorStore) Option { return func(e *Engine) { e.cursor = c } }
func WithLogger(l *slog.Logger) Option {
	return func(e *Engine) {
		if l != nil {
			e.log = l
		}
	}
}

// New builds an Engine bound to a Unipile client and connected account_id.
func New(client *unipile.Client, accountID string, opts ...Option) *Engine {
	e := &Engine{
		client:    client,
		accountID: accountID,
		limits:    DefaultLimits(),
		log:       slog.Default(),
	}
	for _, o := range opts {
		o(e)
	}
	return e
}

// Run executes a full discovery pass: build the rotating source queue, collect
// candidates within the limits, rank them, and run each through the funnel. It
// bounds itself to the run window and stops cleanly on ctx cancellation.
func (e *Engine) Run(ctx context.Context, plan Plan) (RunResult, error) {
	if e.limits.RunWindow > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.limits.RunWindow)
		defer cancel()
	}

	sources := e.buildQueue(ctx, plan)
	locIDs, _ := e.client.ResolveLocationIDs(ctx, e.accountID, plan.Locations, 1)

	cands := e.collect(ctx, plan, sources, locIDs)
	collected := len(cands)

	// Drop off-function titles before ranking: this filter is free, and every
	// candidate that survives it competes for the run's enrichment budget.
	cands = filterByTargetTitle(cands, plan.Titles)

	// The scorer needs the same target titles to apply its deterministic
	// title-mismatch verdict without spending an LLM call.
	plan.Product.TargetTitles = plan.Titles

	rankCandidates(cands, plan.Titles, plan.Locations, e.limits)

	res := RunResult{
		Sources:      len(sources),
		Collected:    collected,
		DroppedTitle: collected - len(cands),
	}
	e.funnel(ctx, plan, cands, &res)
	return res, ctx.Err()
}

// funnel runs the safety-ordered per-candidate pipeline. Order matters: cheap
// location checks and the enrichment cap protect the account by bounding live
// profile views BEFORE any are spent.
func (e *Engine) funnel(ctx context.Context, plan Plan, cands []*Candidate, res *RunResult) {
	for _, c := range cands {
		if ctx.Err() != nil {
			return
		}
		if res.Qualified >= e.limits.DailyQualifiedCap {
			return
		}

		// 2. Location pre-check — drop an already-out-of-region candidate BEFORE
		// spending a profile view.
		if !inRegion(c.Profile.Location, plan.Locations) {
			res.DroppedLoc++
			continue
		}

		// 3. Enrichment cap — bound live profile views (account safety). Skip
		// this candidate rather than ending the run (Omentir uses continue): the
		// candidates are ranked, so the ones past the cap are the lowest-priority
		// anyway, and continuing lets a later already-in-budget path (none today,
		// but kept for parity) still run. The DailyQualifiedCap above is the
		// hard stop.
		if res.Enriched >= e.limits.EnrichmentsPerRun {
			continue
		}

		// 4. Enrich (one live profile view).
		identifier := enrichIdentifier(c.Profile)
		if identifier == "" {
			continue
		}
		enriched, err := e.client.EnrichProfile(ctx, e.accountID, identifier)
		if err != nil {
			e.log.Debug("enrich failed", "identifier", identifier, "error", err)
			continue
		}
		res.Enriched++
		enriched = mergeEnriched(c.Profile, enriched)

		// 5. Drop anonymized placeholders (uncontactable).
		if enriched.IsAnonymized() {
			res.DroppedAnon++
			continue
		}

		// 6. Post-enrichment location check against the real profile location.
		if !inRegion(enriched.Location, plan.Locations) {
			res.DroppedLoc++
			continue
		}

		// 7. Score.
		c.Profile = enriched
		verdict := ScoreResult{}
		if e.scorer != nil {
			v, err := e.scorer.Score(ctx, *c, plan.Product)
			if err != nil {
				e.log.Debug("score failed", "name", enriched.Name, "error", err)
				continue
			}
			verdict = v
		}

		// 8. Gate.
		if verdict.Score < e.limits.QualifiedThreshold {
			res.Rejected++
			continue
		}

		// 9. Save qualified lead.
		lead := QualifiedLead{
			Profile:       enriched,
			FitScore:      verdict.Score,
			ScoreReasons:  verdict.Reasons,
			PrimarySignal: c.primarySignal(),
			LeadReason:    verdict.LeadReason,
		}
		if e.sink != nil {
			if err := e.sink.Save(ctx, lead); err != nil {
				e.log.Warn("save qualified lead failed", "name", enriched.Name, "error", err)
				continue
			}
		}
		res.Qualified++
	}
}

// enrichIdentifier picks the identifier to enrich by: provider_id is the most
// reliable, else the public slug.
func enrichIdentifier(p unipile.Profile) string {
	if id := strings.TrimSpace(p.ProviderID); id != "" {
		return id
	}
	return strings.TrimSpace(p.PublicIdentifier)
}

// mergeEnriched fills gaps in the enriched profile from the search-time profile
// (e.g. Unipile's retrieve endpoint may omit the URL we already had).
func mergeEnriched(base, enriched unipile.Profile) unipile.Profile {
	if strings.TrimSpace(enriched.LinkedInURL) == "" {
		enriched.LinkedInURL = base.LinkedInURL
	}
	if strings.TrimSpace(enriched.ProviderID) == "" {
		enriched.ProviderID = base.ProviderID
	}
	if strings.TrimSpace(enriched.PublicIdentifier) == "" {
		enriched.PublicIdentifier = base.PublicIdentifier
	}
	if strings.TrimSpace(enriched.Name) == "" {
		enriched.Name = base.Name
	}
	if strings.TrimSpace(enriched.Headline) == "" {
		enriched.Headline = base.Headline
	}
	if strings.TrimSpace(enriched.Company) == "" {
		enriched.Company = base.Company
	}
	if strings.TrimSpace(enriched.Location) == "" {
		enriched.Location = base.Location
	}
	return enriched
}
