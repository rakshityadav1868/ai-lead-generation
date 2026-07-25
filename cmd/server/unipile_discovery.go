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
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine/parity"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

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

// unipileSink persists qualified leads through the shared warm-lead path, so
// people/companies/contacts/visibility all behave exactly as before — only the
// source of the lead changed.
type unipileSink struct {
	store      *store.Store
	campaignID string
	// criteria is the company-fit gate. Omentir's scorer decides whether the
	// PERSON is a buyer; this decides whether their COMPANY is one. Omentir has
	// no equivalent — it leans entirely on the 65 score gate — and that is
	// exactly the precision this pipeline keeps on top.
	criteria leads.ICPCriteria
	gateOn   bool

	ingested    int
	skipped     int
	gateDropped int
	gateReasons []string
	// saved is every lead written this run, kept so the caller can run company
	// classification over them. That is what flags competitors and partners in
	// the Contacts UI; without it they are silently untagged.
	saved []leads.PersonLead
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

	// Company-fit gate. The engine has already judged the person a buyer; this
	// asks whether their employer is a company that would actually buy. Only
	// CompanyFit is consulted — re-running the person checks would reject the
	// title variants the LLM scorer exists to accept.
	if s.gateOn {
		person := personLeadForGate(sig)
		s.enrichCompanyAbout(ctx, &person)
		if dec := leads.QualifyLead(s.criteria, person); !dec.CompanyFit {
			s.gateDropped++
			if len(s.gateReasons) < 10 && dec.Label != "" {
				s.gateReasons = append(s.gateReasons, dec.Label)
			}
			return nil
		}
		// Carry the resolved About/industry through so the company row and the
		// classifier get the enriched values rather than blanks.
		sig.CompanyDescription = person.CompanyDescription
		sig.CompanyDomain = person.CompanyDomain
		sig.CompanyIndustry = person.CompanyIndustry
	}

	// Best-effort agent feed row for the activity stream.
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
	s.saved = append(s.saved, personLeadForGate(sig))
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

// personLeadForGate adapts a signal to the shape the company-fit gate reads.
// The gate speaks leads.PersonLead, which is the shared lead shape.
func personLeadForGate(sig signalstore.Signal) leads.PersonLead {
	return leads.PersonLead{
		SignalKind:         sig.SignalKind,
		Name:               sig.PersonName,
		Title:              sig.PersonTitle,
		CompanyName:        sig.CompanyName,
		CompanyDomain:      sig.CompanyDomain,
		CompanyLinkedInURL: sig.CompanyLinkedInURL,
		CompanyDescription: sig.CompanyDescription,
		CompanyIndustry:    sig.CompanyIndustry,
		LinkedInURL:        sig.PersonLinkedInURL,
		Snippet:            sig.TextSnippet,
	}
}

// enrichCompanyAbout fills the company About the need-trigger and end-market
// checks read. Those checks are fail-closed: with no About every lead would be
// dropped, so this must run before the gate, not after. Resolution order is the
// permanent registry cache, then homepage / LinkedIn / search — the same path
// discovery has always used, so an already-resolved company is never re-scraped.
func (s *unipileSink) enrichCompanyAbout(ctx context.Context, lead *leads.PersonLead) {
	if companyclass.HasUsableAbout(lead.CompanyDescription) {
		return
	}
	id := companyclass.ResolveID(lead.CompanyLinkedInURL, lead.CompanyDomain, lead.CompanyName)
	if id != "" {
		if about, ok := companyclass.CachedAbout(id); ok {
			lead.CompanyDescription = about
			return
		}
		if s.store != nil {
			if cached, err := s.store.GetCompanyRegistryAbouts(ctx, []string{id}); err == nil {
				if about, ok := cached[id]; ok && companyclass.HasUsableAbout(about) {
					companyclass.SeedCachedAbouts(cached)
					lead.CompanyDescription = about
					return
				}
			}
		}
	}

	in := companyclass.Input{
		CompanyID:   id,
		Name:        strings.TrimSpace(lead.CompanyName),
		Domain:      companyclass.NormalizeDomain(lead.CompanyDomain),
		SourceURL:   strings.TrimSpace(lead.CompanyLinkedInURL),
		Description: strings.TrimSpace(lead.CompanyDescription),
	}
	companyclass.EnrichAbout(ctx, &in)
	about := strings.TrimSpace(in.Description)
	if about == "" {
		return
	}
	lead.CompanyDescription = about
	if in.Domain != "" {
		lead.CompanyDomain = in.Domain
	}
	if id != "" && companyclass.HasUsableAbout(about) && s.store != nil {
		_ = s.store.SaveCompanyAbout(ctx, id, lead.CompanyName, in.Domain, about)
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
	Sources      int `json:"sources"`
	Collected    int `json:"collected"`
	DroppedTitle int `json:"dropped_off_function_title"`
	Enriched     int `json:"enriched"`
	Qualified    int `json:"qualified"`
	Ingested     int `json:"ingested"`
	SkippedSave  int `json:"skipped_save"`
	GateDropped  int `json:"dropped_company_fit"`

	// saved carries the written leads to the caller for company classification.
	// Not serialised — it is plumbing, not a metric.
	saved       []leads.PersonLead `json:"-"`
	DroppedLoc  int                `json:"dropped_out_of_region"`
	DroppedAnon int                `json:"dropped_anonymous"`
	Rejected    int                `json:"rejected_low_score"`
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
	// The gate is fail-closed, so it may only run when it has something real to
	// check against. Testing raw list length is NOT enough: ICP generation seeds
	// a placeholder need trigger when the model returns none, and the gate
	// ignores placeholders — so a raw-length check would enable a fail-closed
	// filter with nothing to match, dropping 100% of leads for every user who
	// never hand-edited their ICP.
	if cfg != nil {
		criteria := leads.CriteriaFromCampaign(cfg)
		if leads.HasUsableNeedCriteria(criteria) {
			sink.criteria = criteria
			sink.gateOn = true
		} else {
			s.logger.Info("company-fit gate off: no usable need triggers or end markets",
				"campaign", campaignID)
		}
	}
	engine := unipileengine.New(client, accountID,
		unipileengine.WithScorer(parity.NewScorer(s.provider)),
		unipileengine.WithSink(sink),
		unipileengine.WithCursorStore(unipileCursor{store: s.store, campaignID: campaignID}),
		unipileengine.WithLogger(s.logger),
	)

	res, err := engine.Run(ctx, plan)
	out = unipileDiscoveryResult{
		Sources:      res.Sources,
		Collected:    res.Collected,
		DroppedTitle: res.DroppedTitle,
		Enriched:     res.Enriched,
		Qualified:    res.Qualified,
		Ingested:     sink.ingested,
		SkippedSave:  sink.skipped,
		GateDropped:  sink.gateDropped,
		saved:        sink.saved,
		DroppedLoc:   res.DroppedLoc,
		DroppedAnon:  res.DroppedAnon,
		Rejected:     res.Rejected,
	}
	s.logger.Info("unipile discovery funnel",
		"campaign", campaignID,
		"sources", out.Sources,
		"collected", out.Collected,
		"off_function_title", out.DroppedTitle,
		"enriched", out.Enriched,
		"qualified", out.Qualified,
		"ingested", out.Ingested,
		"skipped_save", out.SkippedSave,
		"dropped_company_fit", out.GateDropped,
		"company_fit_examples", sink.gateReasons,
		"out_of_region", out.DroppedLoc,
		"low_score", out.Rejected,
	)
	// A context deadline is the engine's normal stop condition, not a failure.
	if err != nil && ctx.Err() == nil {
		return out, err
	}
	return out, nil
}
