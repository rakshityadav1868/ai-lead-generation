package main

// Unipile people discovery — the Omentir-parity path.
//
// internal/discovery/unipileengine ports Omentir's people engine (collect →
// rank → region gate → enrichment cap → LLM band score → 65 gate) but has no
// callers. This file is the wiring: it turns a campaign's ICP into an engine
// Plan, runs the engine against the user's connected LinkedIn account, and
// persists what qualifies through the existing warm-lead path so Contacts,
// campaigns, and outbound keep working unchanged.
//
// Nothing here does outbound.

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine/parity"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// useUnipileDiscovery reports whether discovery should run the Omentir-parity
// Unipile engine instead of the Clay path. Opt-in via DISCOVERY_ENGINE=unipile
// until it has proven itself against real campaigns; anything else (including
// unset) keeps the existing Clay behaviour.
func useUnipileDiscovery() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("DISCOVERY_ENGINE")), "unipile")
}

// ── cursor ──────────────────────────────────────────────────────────────────

// unipileCursor adapts the campaign's stored rotation position to the engine's
// CursorStore.
type unipileCursor struct {
	store      *store.Store
	campaignID string
}

func (c unipileCursor) Load(ctx context.Context) int {
	return c.store.UnipileSourceCursor(ctx, c.campaignID)
}

func (c unipileCursor) Save(ctx context.Context, cursor int) error {
	return c.store.SaveUnipileSourceCursor(ctx, c.campaignID, cursor)
}

// ── sink ────────────────────────────────────────────────────────────────────

// unipileSink persists qualified leads through the same warm-lead path Clay
// ingestion uses, so people/companies/contacts/visibility all behave identically
// — only the source of the lead changed.
type unipileSink struct {
	store      *store.Store
	campaignID string
	ingested   int
	skipped    int
}

// Save writes one qualified lead. UpsertWarmLeadFromSignal refuses leads with no
// real employer, so a candidate whose company never resolved is counted as
// skipped rather than treated as an error — that is expected attrition, not a
// failure of the run.
func (s *unipileSink) Save(ctx context.Context, lead unipileengine.QualifiedLead) error {
	sig := signalFromQualifiedLead(s.campaignID, lead)
	if strings.TrimSpace(sig.PersonLinkedInURL) == "" {
		s.skipped++
		return nil
	}

	// Best-effort agent feed row, same as the Clay path.
	if _, err := s.store.InsertLinkedInSignal(ctx, sig); err != nil {
		_ = err
	}

	personID, _, err := s.store.UpsertWarmLeadFromSignal(ctx, sig)
	if err != nil {
		return err
	}
	if personID == "" {
		s.skipped++
		return nil
	}
	s.ingested++
	return nil
}

// signalFromQualifiedLead maps the engine's verdict onto the store's signal
// shape. The LLM fit score and its reasons ride along so the warm-lead write
// records the real judgement instead of re-deriving a keyword heuristic.
func signalFromQualifiedLead(campaignID string, lead unipileengine.QualifiedLead) signalstore.Signal {
	p := lead.Profile

	// Every Unipile lead is an ICP match rather than a job-change or hiring
	// event: the engine finds people whose job needs the product, not people
	// who just moved.
	snippet := strings.TrimSpace(lead.LeadReason)
	if snippet == "" {
		snippet = strings.TrimSpace(p.Summary)
	}
	if snippet == "" {
		snippet = signalSourceLabel(lead.PrimarySignal)
	}

	return signalstore.Signal{
		CampaignID:        campaignID,
		SignalKind:        signalstore.KindICPMatch,
		PersonLinkedInURL: strings.TrimSpace(p.LinkedInURL),
		PersonName:        strings.TrimSpace(p.Name),
		PersonTitle:       strings.TrimSpace(p.Headline),
		CompanyName:       strings.TrimSpace(p.Company),
		SourceURL:         strings.TrimSpace(p.LinkedInURL),
		TextSnippet:       snippet,
		ICPMatch:          true,
		ObservedAt:        time.Now().UTC(),
		SourceTags:        []string{"unipile"},
		FitScore:          lead.FitScore,
		ScoreReasons:      lead.ScoreReasons,
	}
}

// signalSourceLabel describes how a person surfaced, for the Contacts "why".
func signalSourceLabel(t unipileengine.SignalType) string {
	switch t {
	case unipileengine.SignalPostComment:
		return "Commented on a relevant LinkedIn post"
	case unipileengine.SignalPostReaction:
		return "Reacted to a relevant LinkedIn post"
	case unipileengine.SignalKeywordSearch:
		return "Matched a LinkedIn keyword search"
	case unipileengine.SignalProfileSearch:
		return "Matched a target job title"
	default:
		return "Matched the ideal customer profile"
	}
}

// ── plan ────────────────────────────────────────────────────────────────────

// buildUnipilePlanInput turns the campaign ICP + business profile into planner
// input. BuyerTitles/SearchKeywords/PainPoints are the people-search fields
// added in #65/#66; DecisionMakerRoles is the narrower budget-holder list and is
// only a seed here, never the whole search.
func buildUnipilePlanInput(cfg *campaign.CampaignConfig, profile *business.BusinessProfile) parity.PlanInput {
	in := parity.PlanInput{}
	if cfg != nil {
		ic := cfg.IdealCustomer
		in.SeedTitles = dedupeStrings(append(append([]string{}, ic.BuyerTitles...), cfg.DecisionMakerRoles...))
		in.Industries = ic.Industries
		in.Locations = ic.Countries
		in.CompetitorURLs = cfg.CompetitorURLs
		in.Prompt = prospectPrompt(cfg)
	}
	if profile != nil {
		in.Product = unipileengine.ProductProfile{
			Name:          profile.Name,
			Description:   profile.Description,
			CompanyName:   profile.Name,
			CompanyDomain: profile.WebsiteURL,
			ICPSummary:    icpSummary(cfg),
		}
	}
	return in
}

// prospectPrompt renders the ICP as the free-text prospect definition the
// planner reasons over, leading with the need triggers and end markets since
// those are what separate a real buyer from a title match.
func prospectPrompt(cfg *campaign.CampaignConfig) string {
	if cfg == nil {
		return ""
	}
	ic := cfg.IdealCustomer
	var b strings.Builder
	if len(ic.NeedTriggers) > 0 {
		b.WriteString("The company must actually do this to need the product: ")
		b.WriteString(strings.Join(ic.NeedTriggers, "; "))
		b.WriteString(".\n")
	}
	if len(ic.EndMarkets) > 0 {
		b.WriteString("They sell to / operate in: ")
		b.WriteString(strings.Join(ic.EndMarkets, "; "))
		b.WriteString(".\n")
	}
	if len(ic.TargetBuyers) > 0 {
		b.WriteString("Buyer personas: ")
		b.WriteString(strings.Join(ic.TargetBuyers, "; "))
		b.WriteString(".\n")
	}
	if len(ic.PainPoints) > 0 {
		b.WriteString("Pains they post about: ")
		b.WriteString(strings.Join(ic.PainPoints, "; "))
		b.WriteString(".\n")
	}
	if len(ic.SearchKeywords) > 0 {
		b.WriteString("Search phrases that surface them: ")
		b.WriteString(strings.Join(ic.SearchKeywords, ", "))
		b.WriteString(".\n")
	}
	return strings.TrimSpace(b.String())
}

// icpSummary is the compact ICP the scorer judges fit against.
func icpSummary(cfg *campaign.CampaignConfig) string {
	if cfg == nil {
		return ""
	}
	ic := cfg.IdealCustomer
	var parts []string
	if len(ic.NeedTriggers) > 0 {
		parts = append(parts, "needs: "+strings.Join(ic.NeedTriggers, "; "))
	}
	if len(ic.EndMarkets) > 0 {
		parts = append(parts, "end markets: "+strings.Join(ic.EndMarkets, "; "))
	}
	if len(ic.Industries) > 0 {
		parts = append(parts, "industries: "+strings.Join(ic.Industries, ", "))
	}
	if len(ic.Countries) > 0 {
		parts = append(parts, "regions: "+strings.Join(ic.Countries, ", "))
	}
	return strings.Join(parts, " | ")
}

// excludeKeysFromLinkedInURLs builds engine dedupe keys from the LinkedIn URLs
// this campaign already holds.
//
// unipile.Profile.DedupeKey prefers the provider id (unprefixed), then
// "pi:<public identifier>", then "url:<url>". We only have URLs, so we emit the
// "pi:" and "url:" forms. Search results that carry a provider id therefore
// still slip through this pre-filter — that costs a wasted profile view, not a
// duplicate lead, because the warm-lead upsert dedupes on person identity
// anyway. Excluding those properly would require storing the provider id
// alongside the person, which is a separate change.
func excludeKeysFromLinkedInURLs(urls map[string]struct{}) map[string]struct{} {
	keys := make(map[string]struct{}, len(urls)*2)
	for u := range urls {
		u = strings.ToLower(strings.TrimSpace(u))
		if u == "" {
			continue
		}
		keys["url:"+u] = struct{}{}
		if slug := unipile.IdentifierFromURL(u); slug != "" {
			keys["pi:"+slug] = struct{}{}
		}
	}
	return keys
}

func dedupeStrings(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		k := strings.ToLower(s)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, s)
	}
	return out
}

// ── runner ──────────────────────────────────────────────────────────────────

// unipileDiscoveryResult reports the funnel so "the agent found nobody" is
// always diagnosable: each counter says where candidates died.
type unipileDiscoveryResult struct {
	Sources     int `json:"sources"`
	Collected   int `json:"collected"`
	Enriched    int `json:"enriched"`
	Qualified   int `json:"qualified"`
	Ingested    int `json:"ingested"`
	SkippedSave int `json:"skipped_save"`
	DroppedLoc  int `json:"dropped_out_of_region"`
	DroppedAnon int `json:"dropped_anonymous"`
	Rejected    int `json:"rejected_low_score"`
}

// runUnipileDiscovery executes one Omentir-parity discovery pass for a campaign.
// It returns a clear error when the prerequisites are missing (no Unipile
// credentials, no connected LinkedIn account) rather than silently finding
// nothing, because those two look identical in the UI otherwise.
func (s *server) runUnipileDiscovery(
	ctx context.Context,
	userID, campaignID string,
	fullRun bool,
) (unipileDiscoveryResult, error) {
	var out unipileDiscoveryResult

	client, ok := unipile.NewFromEnv()
	if !ok {
		return out, fmt.Errorf("unipile is not configured (set UNIPILE_DSN and UNIPILE_API_KEY)")
	}

	accountID, err := s.store.UserUnipileAccountID(ctx, userID)
	if err != nil {
		return out, fmt.Errorf("look up connected LinkedIn account: %w", err)
	}
	if strings.TrimSpace(accountID) == "" {
		return out, fmt.Errorf("no LinkedIn account connected for this user")
	}

	cfg, profileID, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return out, fmt.Errorf("load campaign ICP: %w", err)
	}
	var profile *business.BusinessProfile
	if profileID != "" {
		if p, perr := s.store.GetBusinessProfile(ctx, profileID); perr == nil {
			profile = p
		}
	}

	plan := parity.PlanPeopleSearch(ctx, s.provider, buildUnipilePlanInput(cfg, profile))
	plan.FullRun = fullRun
	if cfg != nil {
		plan.Locations = cfg.IdealCustomer.Countries
	}

	// Page past people this campaign already has: LinkedIn serves the same
	// first page for the same query every day, so without this a mature
	// campaign re-reads yesterday's results and discovers nobody new.
	if known, kerr := s.store.ListWarmLeadLinkedInURLs(ctx, campaignID); kerr == nil && len(known) > 0 {
		plan.ExcludeKeys = excludeKeysFromLinkedInURLs(known)
	}

	sink := &unipileSink{store: s.store, campaignID: campaignID}
	engine := unipileengine.New(client, accountID,
		unipileengine.WithScorer(parity.NewScorer(s.provider)),
		unipileengine.WithSink(sink),
		unipileengine.WithCursorStore(unipileCursor{store: s.store, campaignID: campaignID}),
		unipileengine.WithLogger(s.logger),
	)

	res, err := engine.Run(ctx, plan)
	out = unipileDiscoveryResult{
		Sources:     res.Sources,
		Collected:   res.Collected,
		Enriched:    res.Enriched,
		Qualified:   res.Qualified,
		Ingested:    sink.ingested,
		SkippedSave: sink.skipped,
		DroppedLoc:  res.DroppedLoc,
		DroppedAnon: res.DroppedAnon,
		Rejected:    res.Rejected,
	}
	s.logger.Info("unipile discovery funnel",
		"campaign", campaignID,
		"sources", out.Sources,
		"collected", out.Collected,
		"enriched", out.Enriched,
		"qualified", out.Qualified,
		"ingested", out.Ingested,
		"skipped_save", out.SkippedSave,
		"out_of_region", out.DroppedLoc,
		"low_score", out.Rejected,
	)
	// A context deadline is the engine's normal stop condition, not a failure.
	if err != nil && ctx.Err() == nil {
		return out, err
	}
	return out, nil
}
