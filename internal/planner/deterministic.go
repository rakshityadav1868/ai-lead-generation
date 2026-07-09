package planner

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

// signalBaseWeight is the intrinsic buying-intent strength of each signal,
// independent of the campaign. Position in the campaign's list adds a bonus on
// top of this (earlier = the user cares more).
var signalBaseWeight = map[campaign.BuyingSignal]int{
	campaign.SignalRecentlyRaisedFunding: 90,
	campaign.SignalRecentExpansion:       82,
	campaign.SignalNewExecutiveHired:     80,
	campaign.SignalTechnologyMigration:   78,
	campaign.SignalHiringSDRs:            76,
	campaign.SignalLookingForAutomation:  74,
	campaign.SignalGrowingSalesTeam:      72,
	campaign.SignalHiring:                70,
	campaign.SignalProductLaunch:         68,
	campaign.SignalAIAdoption:            66,
	campaign.SignalGrowingEngTeam:        64,
	campaign.SignalHiringCS:              60,
	campaign.SignalActiveOnLinkedIn:      55,
}

// postSignals are buying signals that surface primarily in LinkedIn posts /
// content rather than on static company pages.
var postSignals = map[campaign.BuyingSignal]bool{
	campaign.SignalHiring:               true,
	campaign.SignalHiringSDRs:           true,
	campaign.SignalHiringCS:             true,
	campaign.SignalGrowingEngTeam:       true,
	campaign.SignalGrowingSalesTeam:     true,
	campaign.SignalProductLaunch:        true,
	campaign.SignalLookingForAutomation: true,
	campaign.SignalActiveOnLinkedIn:     true,
	campaign.SignalTechnologyMigration:  true,
	campaign.SignalNewExecutiveHired:    true,
}

// signalPostHint maps a signal to a short intent phrase used when generating
// deterministic LinkedIn post queries.
var signalPostHint = map[campaign.BuyingSignal]string{
	campaign.SignalRecentlyRaisedFunding: "raised funding",
	campaign.SignalHiring:                "hiring",
	campaign.SignalHiringSDRs:            "hiring SDRs",
	campaign.SignalHiringCS:              "hiring customer success",
	campaign.SignalGrowingEngTeam:        "growing engineering team",
	campaign.SignalGrowingSalesTeam:      "growing sales team",
	campaign.SignalProductLaunch:         "product launch",
	campaign.SignalLookingForAutomation:  "looking for automation",
	campaign.SignalRecentExpansion:       "expanding team",
	campaign.SignalTechnologyMigration:   "switching platforms",
	campaign.SignalNewExecutiveHired:     "new executive hire",
}

// assembleDeterministic builds every part of the plan that is a direct,
// reproducible projection of the inputs. The LLM layer (if enabled) only adds
// creative artifacts on top of this skeleton.
func (p *Planner) assembleDeterministic(profile *business.BusinessProfile, cfg *campaign.CampaignConfig) *LeadSearchPlan {
	plan := &LeadSearchPlan{
		CampaignID:   cfg.CampaignID,
		BusinessName: profile.Name,
		Goal:         goalLabel(cfg.Goal),
	}

	// WHERE: regions from the ideal-customer geography ("Global" collapses to
	// no region filter so Discovery searches everywhere).
	plan.SearchRegions = normalizedRegions(cfg.IdealCustomer.Countries)

	// WHAT: industries — union of campaign ICP industries and business profile
	// target industries (the campaign takes precedence but the profile fills
	// gaps when the user left it broad).
	industries := newSet()
	industries.addAll(cfg.IdealCustomer.Industries)
	if len(cfg.IdealCustomer.Industries) == 0 {
		industries.addAll(profile.TargetIndustries)
	}
	plan.TargetIndustries = industries.sorted()

	// WHAT: company sizes — campaign first, profile as fallback.
	sizes := newSet()
	for _, s := range cfg.IdealCustomer.CompanySizes {
		sizes.add(string(s))
	}
	if sizes.len() == 0 {
		sizes.addAll(profile.TargetCompanySizes)
	}
	plan.TargetCompanySizes = sizes.sorted()

	// WHO: decision-maker roles, enriched with seniority/department inferred
	// from the profile's buyer personas when they match.
	plan.DecisionMakerRoles = buildRoles(cfg.DecisionMakerRoles, profile.BuyerPersonas)

	// Buying signals, weighted deterministically.
	plan.BuyingSignals = buildWeightedSignals(cfg.BuyingSignals)

	// WHERE (sources): always company + web; add posts when any signal is
	// post-observable (which is the common case).
	plan.SearchSources = selectSources(cfg.BuyingSignals)

	// Exclusions — copied straight through (already normalized by the campaign
	// layer), with company sizes stringified.
	plan.ExcludedIndustries = dedupeStrings(cfg.Exclusions.Industries)
	plan.ExcludedCompanies = mergeExcludedCompanies(cfg.Exclusions)
	plan.ExcludedRegions = normalizedRegions(cfg.Exclusions.Countries)
	plan.ExcludedTechnologies = dedupeStrings(cfg.Exclusions.Technologies)
	plan.ExcludedKeywords = dedupeStrings(cfg.Exclusions.Keywords)

	// Filters.
	plan.Filters = PlanFilters{
		RevenueRange:  cfg.SearchFilters.RevenueRange,
		FundingStage:  cfg.SearchFilters.FundingStage,
		EmployeeCount: cfg.SearchFilters.EmployeeCount,
	}

	// Budgets.
	plan.MaxCompanies = p.cfg.MaxCompanies
	plan.MaxContacts = p.cfg.MaxContacts

	// Prioritization rules and qualification hints — deterministic base set.
	plan.PrioritizationRules = basePrioritizationRules(cfg)
	plan.QualificationHints = baseQualificationHints(profile, cfg)

	return plan
}

// selectSources chooses discovery sources based on the requested signals.
func selectSources(signals []campaign.BuyingSignal) []SearchSource {
	sources := []SearchSource{SourceLinkedInCompany}
	for _, s := range signals {
		if postSignals[s] {
			sources = append(sources, SourceLinkedInPosts)
			break
		}
	}
	sources = append(sources, SourceWeb)
	return sources
}

// buildWeightedSignals converts campaign signals into weighted signals. Earlier
// entries (the ones the user pre-selected / ranked first) get a position bonus.
func buildWeightedSignals(signals []campaign.BuyingSignal) []WeightedSignal {
	out := make([]WeightedSignal, 0, len(signals))
	for i, s := range signals {
		base, ok := signalBaseWeight[s]
		if !ok {
			base = 50 // unknown/custom signal
		}
		bonus := 15 - i*3
		if bonus < 0 {
			bonus = 0
		}
		weight := clamp(base+bonus, 0, 100)

		src := SourceLinkedInCompany
		if postSignals[s] {
			src = SourceLinkedInPosts
		}

		out = append(out, WeightedSignal{
			ID:        string(s),
			Label:     signalLabel(s),
			Weight:    weight,
			Source:    src,
			Rationale: fmt.Sprintf("Prioritized buying signal: %s.", signalLabel(s)),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Weight > out[j].Weight })
	return out
}

// buildRoles turns role titles into structured Role entries, borrowing
// seniority/department from matching buyer personas when available. Roles keep
// their configured order as the priority signal (first = highest).
func buildRoles(roles []string, personas []business.Persona) []Role {
	out := make([]Role, 0, len(roles))
	seen := make(map[string]bool)
	for i, title := range roles {
		title = strings.TrimSpace(title)
		if title == "" {
			continue
		}
		key := strings.ToLower(title)
		if seen[key] {
			continue
		}
		seen[key] = true

		r := Role{Title: title, Priority: priorityForIndex(i, len(roles))}
		for _, persona := range personas {
			if strings.EqualFold(persona.Title, title) {
				r.Seniority = persona.Seniority
				r.Department = persona.Department
				break
			}
		}
		out = append(out, r)
	}
	return out
}

// basePrioritizationRules produces the deterministic ranking rules that apply
// to essentially every campaign, tuned slightly by goal.
func basePrioritizationRules(cfg *campaign.CampaignConfig) []PrioritizationRule {
	rules := []PrioritizationRule{
		{Name: "ICP industry match", Description: "Companies in a target industry rank above adjacent or unrelated ones.", Weight: 90},
		{Name: "Company size fit", Description: "Companies within the target size bands rank higher.", Weight: 80},
		{Name: "Buying signal strength", Description: "Companies exhibiting higher-weighted buying signals rank higher.", Weight: 85},
	}
	if len(cfg.IdealCustomer.Countries) > 0 && !onlyGlobal(cfg.IdealCustomer.Countries) {
		rules = append(rules, PrioritizationRule{
			Name: "Geographic match", Description: "Companies located in the target regions rank higher.", Weight: 70,
		})
	}
	switch cfg.Goal {
	case campaign.GoalBookDemos, campaign.GoalSellProduct:
		rules = append(rules, PrioritizationRule{
			Name: "Purchase readiness", Description: "Prioritize companies showing active, in-market buying intent to maximize demo/sales conversion.", Weight: 88,
		})
	case campaign.GoalFindPartners, campaign.GoalFindAgencies:
		rules = append(rules, PrioritizationRule{
			Name: "Ecosystem fit", Description: "Prioritize companies whose offering complements ours for partnership potential.", Weight: 75,
		})
	}
	return rules
}

// baseQualificationHints derives advisory scoring guidance from the inputs.
// Positive hints come from targets and signals; negative hints from exclusions.
func baseQualificationHints(profile *business.BusinessProfile, cfg *campaign.CampaignConfig) []QualificationHint {
	var hints []QualificationHint

	if len(cfg.IdealCustomer.Industries) > 0 {
		hints = append(hints, QualificationHint{
			Attribute: "industry", Direction: HintPositive, Weight: 85,
			Rationale: "Matches a target industry: " + strings.Join(cfg.IdealCustomer.Industries, ", ") + ".",
		})
	}
	if len(cfg.IdealCustomer.CompanySizes) > 0 {
		hints = append(hints, QualificationHint{
			Attribute: "company_size", Direction: HintPositive, Weight: 70,
			Rationale: "Falls within the target size bands.",
		})
	}
	if len(profile.PainPoints) > 0 {
		hints = append(hints, QualificationHint{
			Attribute: "pain_point_evidence", Direction: HintPositive, Weight: 75,
			Rationale: "Shows evidence of a pain we solve: " + strings.Join(truncateSlice(profile.PainPoints, 3), ", ") + ".",
		})
	}
	// Negative hints from exclusions.
	if len(cfg.Exclusions.Industries) > 0 {
		hints = append(hints, QualificationHint{
			Attribute: "industry", Direction: HintNegative, Weight: 90,
			Rationale: "Belongs to an excluded industry: " + strings.Join(cfg.Exclusions.Industries, ", ") + ".",
		})
	}
	if len(cfg.Exclusions.Technologies) > 0 {
		hints = append(hints, QualificationHint{
			Attribute: "technology", Direction: HintNegative, Weight: 60,
			Rationale: "Uses an excluded technology: " + strings.Join(cfg.Exclusions.Technologies, ", ") + ".",
		})
	}
	return hints
}

// ---------------------------------------------------------------------------
// Deterministic query fallback
// ---------------------------------------------------------------------------

// fallbackQueries generates a diverse, deterministic query set from the plan
// skeleton. Used when the LLM layer is disabled or fails, so the planner always
// emits an executable plan.
func fallbackQueries(plan *LeadSearchPlan, cfg *campaign.CampaignConfig) []SearchQuery {
	var queries []SearchQuery
	seen := make(map[string]bool)
	add := func(q string, src SearchSource, cat, intent string, pr Priority) {
		q = strings.TrimSpace(q)
		if q == "" {
			return
		}
		key := strings.ToLower(string(src) + "|" + q)
		if seen[key] {
			return
		}
		seen[key] = true
		queries = append(queries, SearchQuery{Query: q, Source: src, Category: cat, Intent: intent, Priority: pr})
	}

	hasPosts := false
	for _, s := range plan.SearchSources {
		if s == SourceLinkedInPosts {
			hasPosts = true
		}
	}

	// Company queries: industry × size, and plain industry.
	for _, ind := range plan.TargetIndustries {
		add(ind, SourceLinkedInCompany, "Industry", "Find companies in the target industry", PriorityHigh)
		for _, size := range plan.TargetCompanySizes {
			add(size+" "+ind, SourceLinkedInCompany, "Industry × Size",
				"Find "+size+" companies in "+ind, PriorityMedium)
		}
	}
	// If no industries were configured, fall back to product keywords.
	if len(plan.TargetIndustries) == 0 {
		for _, kw := range truncateSlice(cfg.IdealCustomer.Industries, 0) {
			add(kw, SourceLinkedInCompany, "Keyword", "Keyword-based company search", PriorityMedium)
		}
	}

	// Reference companies → lookalikes.
	for _, ref := range cfg.ReferenceCompanies {
		add("companies like "+ref, SourceWeb, "Lookalike", "Find companies similar to a reference", PriorityMedium)
	}

	// Post queries from buying signals × industries.
	if hasPosts {
		for _, sig := range cfg.BuyingSignals {
			hint := signalPostHint[sig]
			if hint == "" {
				continue
			}
			if len(plan.TargetIndustries) == 0 {
				add(hint, SourceLinkedInPosts, "Buying Signal", "Find posts signaling "+hint, PriorityHigh)
				continue
			}
			for _, ind := range plan.TargetIndustries {
				add(ind+" "+hint, SourceLinkedInPosts, "Buying Signal",
					"Find "+ind+" companies "+hint, PriorityHigh)
			}
		}
		// Role-based hiring posts.
		for _, role := range plan.DecisionMakerRoles {
			add("hiring "+role.Title, SourceLinkedInPosts, "Hiring Intent",
				"Find companies hiring for "+role.Title, PriorityMedium)
		}
	}

	return queries
}

// baseStrategy produces a short, deterministic strategy narrative used when the
// LLM does not supply one.
func baseStrategy(plan *LeadSearchPlan) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Target %s", joinOr(plan.TargetIndustries, "companies across industries"))
	if len(plan.TargetCompanySizes) > 0 {
		fmt.Fprintf(&sb, " (%s)", strings.Join(plan.TargetCompanySizes, ", "))
	}
	if len(plan.SearchRegions) > 0 {
		fmt.Fprintf(&sb, " in %s", strings.Join(plan.SearchRegions, ", "))
	}
	if len(plan.BuyingSignals) > 0 {
		fmt.Fprintf(&sb, ", prioritizing %s", plan.BuyingSignals[0].Label)
	}
	fmt.Fprintf(&sb, ", reaching %s.", joinOr(rolesTitles(plan.DecisionMakerRoles), "decision makers"))
	return sb.String()
}

// ---------------------------------------------------------------------------
// small helpers
// ---------------------------------------------------------------------------

func priorityForIndex(i, n int) Priority {
	switch {
	case i == 0:
		return PriorityHigh
	case n > 1 && i >= (n+1)/2:
		return PriorityLow
	default:
		return PriorityMedium
	}
}

func normalizedRegions(countries []string) []string {
	if onlyGlobal(countries) {
		return nil
	}
	return dedupeStrings(countries)
}

func onlyGlobal(countries []string) bool {
	if len(countries) == 0 {
		return true
	}
	for _, c := range countries {
		if !strings.EqualFold(strings.TrimSpace(c), "global") {
			return false
		}
	}
	return true
}

func mergeExcludedCompanies(ex campaign.Exclusions) []string {
	s := newSet()
	s.addAll(ex.Companies)
	s.addAll(ex.Competitors)
	s.addAll(ex.ExistingCustomers)
	return s.sorted()
}

func signalLabel(s campaign.BuyingSignal) string {
	if lbl, ok := campaign.BuyingSignalLabels[s]; ok {
		return lbl
	}
	return string(s)
}

func goalLabel(g campaign.Goal) string {
	if lbl, ok := campaign.GoalLabels[g]; ok {
		return lbl
	}
	return string(g)
}

func rolesTitles(roles []Role) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, r.Title)
	}
	return out
}

func joinOr(items []string, fallback string) string {
	if len(items) == 0 {
		return fallback
	}
	return strings.Join(items, ", ")
}

func truncateSlice(in []string, max int) []string {
	if max <= 0 || len(in) <= max {
		return in
	}
	return in[:max]
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
