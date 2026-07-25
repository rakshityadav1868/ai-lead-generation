package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// resolveSuggestedProductCategory maps model output onto the closed enum and
// falls back to keyword inference from the business profile when empty/wrong.
func resolveSuggestedProductCategory(profile *business.BusinessProfile, raw string) string {
	cat := companyclass.NormalizeProductCategory(raw)
	about := ""
	if profile != nil {
		var parts []string
		for _, s := range []string{profile.Name, profile.Tagline, profile.Description} {
			if strings.TrimSpace(s) != "" {
				parts = append(parts, s)
			}
		}
		for _, pr := range profile.Products {
			if pr.Name != "" {
				parts = append(parts, pr.Name)
			}
			if pr.Description != "" {
				parts = append(parts, pr.Description)
			}
		}
		for _, f := range profile.Features {
			if f.Name != "" {
				parts = append(parts, f.Name)
			}
		}
		for _, p := range profile.PainPoints {
			parts = append(parts, p)
		}
		for _, u := range profile.UseCases {
			parts = append(parts, u)
		}
		about = strings.Join(parts, " ")
	}
	// Model empty or generic "other" → infer.
	if cat == "" || cat == companyclass.CatOther {
		if inferred, conf := companyclass.InferProductCategoryFromAbout(about, ""); inferred != companyclass.CatOther && conf >= 0.5 {
			return inferred
		}
		if cat == "" {
			return companyclass.CatOther
		}
		return cat
	}
	// Model said lead_generation but about clearly describes something else
	// (common over-default) → prefer high-confidence inference.
	if cat == companyclass.CatLeadGeneration {
		if inferred, conf := companyclass.InferProductCategoryFromAbout(about, ""); inferred != companyclass.CatOther &&
			inferred != companyclass.CatLeadGeneration && conf >= 0.7 {
			return inferred
		}
	}
	return cat
}

// profileBrief renders the business profile as compact context for prompts.
func profileBrief(p *business.BusinessProfile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Company: %s\nWebsite: %s\n", p.Name, p.WebsiteURL)
	if p.Tagline != "" {
		fmt.Fprintf(&b, "Tagline: %s\n", p.Tagline)
	}
	if p.Description != "" {
		fmt.Fprintf(&b, "Description: %s\n", p.Description)
	}
	if len(p.Products) > 0 {
		names := make([]string, 0, len(p.Products))
		for _, pr := range p.Products {
			names = append(names, pr.Name)
		}
		fmt.Fprintf(&b, "Products: %s\n", strings.Join(names, ", "))
	}
	if len(p.Features) > 0 {
		names := make([]string, 0, len(p.Features))
		for _, f := range p.Features {
			names = append(names, f.Name)
		}
		fmt.Fprintf(&b, "Features: %s\n", strings.Join(names, ", "))
	}
	if p.BusinessModel != nil {
		fmt.Fprintf(&b, "Business model: %s\n", p.BusinessModel.Type)
	}
	if len(p.TargetIndustries) > 0 {
		fmt.Fprintf(&b, "Target industries: %s\n", strings.Join(p.TargetIndustries, ", "))
	}
	if len(p.TargetCompanySizes) > 0 {
		fmt.Fprintf(&b, "Target company sizes: %s\n", strings.Join(p.TargetCompanySizes, ", "))
	}
	if len(p.BuyerPersonas) > 0 {
		names := make([]string, 0, len(p.BuyerPersonas))
		for _, bp := range p.BuyerPersonas {
			names = append(names, bp.Title)
		}
		fmt.Fprintf(&b, "Buyer personas: %s\n", strings.Join(names, ", "))
	}
	if len(p.PainPoints) > 0 {
		fmt.Fprintf(&b, "Pain points solved: %s\n", strings.Join(p.PainPoints, "; "))
	}
	if len(p.UseCases) > 0 {
		fmt.Fprintf(&b, "Use cases: %s\n", strings.Join(p.UseCases, "; "))
	}
	if len(p.Keywords) > 0 {
		fmt.Fprintf(&b, "Keywords: %s\n", strings.Join(p.Keywords, ", "))
	}
	return b.String()
}

// ─── Step 2a - AI campaign suggestion (pre-fills the goals form) ─────────────

type suggestRequest struct {
	UserID            string `json:"user_id"`
	BusinessProfileID string `json:"business_profile_id"`
}

func (s *server) handleCampaignSuggest(w http.ResponseWriter, r *http.Request) {
	var req suggestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BusinessProfileID == "" {
		writeError(w, http.StatusBadRequest, "business_profile_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "load", Label: "Loading your business profile"},
		{Key: "suggest", Label: "Designing your campaign"},
	}
	jobID, err := s.runJob(req.UserID, "", "campaign_suggest", stages, 3*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "load", "Loading your business profile…", 10)
			profile, err := s.store.GetBusinessProfile(ctx, req.BusinessProfileID)
			if err != nil {
				return nil, err
			}
			s.stage(jobID, "suggest", "Designing your campaign with AI…", 40)

			var suggestion struct {
				CampaignName    string   `json:"campaign_name"`
				Goal            string   `json:"goal"`
				Tone            string   `json:"tone"`
				Priority        string   `json:"priority"`
				PainPoints      []string `json:"pain_points"`
				Objections      []string `json:"objections"`
				CTA             string   `json:"cta"`
				Language        string   `json:"language"`
				Rationale       string   `json:"rationale"`
				ProductCategory string   `json:"product_category"`
			}
			cats := strings.Join(companyclass.AllowedProductCategories, ", ")
			system := "You are a B2B outbound campaign strategist. Respond with a single JSON object only - no prose, no markdown."
			user := fmt.Sprintf(`Given this business, suggest the best first outbound campaign configuration.

%s

PRODUCT CATEGORY (required — pick exactly ONE closed enum value for what THIS company sells):
  %s

Guidance for product_category (read the product, NOT the campaign goal):
  - GPU / model training / inference infra / AI cloud → vertical_saas or devtools (NOT lead_generation)
  - ATS / hiring / recruiting → recruiting_ats
  - Consent / privacy / compliance for websites → security_compliance
  - Outbound prospecting / find buyers / Clay-like GTM → lead_generation
  - Dialer / sequences / sales engagement → sales_engagement
  - Contact data / enrichment → data_enrichment
  - Generic B2B SaaS for a specific industry → vertical_saas
  NEVER default to lead_generation unless the product is actually lead gen / prospecting software.

Return JSON with exactly these fields:
{
  "campaign_name": "short campaign name",
  "goal": one of "meetings" | "pipeline" | "replies" | "revenue" | "relationships",
  "tone": one of "professional" | "friendly" | "founder" | "technical" | "direct",
  "priority": one of "reply_rate" | "meetings" | "pipeline" | "revenue",
  "pain_points": [3-5 customer pain points this campaign should lead with],
  "objections": [2-4 likely customer objections],
  "cta": "the call-to-action to use in outreach (one sentence)",
  "language": "outreach language, e.g. English",
  "product_category": "one enum value from the list above",
  "rationale": "2 sentences: why this campaign + why this product_category fits the product"
}`, profileBrief(profile), cats)

			if err := s.completeJSON(ctx, system, user, &suggestion); err != nil {
				return nil, err
			}
			// Normalize / fill product_category from business profile when model
			// omits or defaults wrongly to lead_generation for non-GTM products.
			suggestion.ProductCategory = resolveSuggestedProductCategory(profile, suggestion.ProductCategory)
			return suggestion, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// ─── Step 2b - Campaign strategy synthesis (after the user saves goals) ──────

type campaignJobRequest struct {
	UserID     string `json:"user_id"`
	CampaignID string `json:"campaign_id"`
}

func (s *server) handleCampaignStrategy(w http.ResponseWriter, r *http.Request) {
	var req campaignJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "load", Label: "Loading campaign goals"},
		{Key: "strategy", Label: "Building campaign strategy"},
		{Key: "save", Label: "Saving strategy"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "campaign_strategy", stages, 5*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "load", "Loading campaign goals…", 10)
			profile, answers, err := s.loadCampaignContext(ctx, req.CampaignID)
			if err != nil {
				return nil, err
			}
			s.stage(jobID, "strategy", "Synthesizing campaign, message and offer strategy…", 35)

			var strategy map[string]any
			system := "You are a senior GTM strategist. Respond with a single JSON object only - no prose, no markdown."
			user := fmt.Sprintf(`Design the complete outbound strategy for this campaign.

BUSINESS:
%s

CAMPAIGN ANSWERS (from the founder):
%s

CRITICAL PERSONA RULE: The primary_persona and secondary_persona MUST reflect who actually holds budget authority and business responsibility for the problem this product solves. Derive the buyer role directly from the product's core value prop:
- Sales/CRM/outreach tool → VP Sales, Head of Sales, CRO, Sales Director
- Marketing tool → CMO, VP Marketing, Head of Demand Gen, Marketing Director
- HR/recruiting tool → CHRO, VP People, Head of Talent, Recruiting Manager
- Finance/billing tool → CFO, VP Finance, Head of Finance
- Developer/infra tool → CTO, VP Engineering, Head of Platform
- Data/analytics tool → Chief Data Officer, VP Data, Head of Analytics
- Legal/compliance tool → General Counsel, Chief Compliance Officer
NEVER default to CTO or VP Engineering unless the product is explicitly a developer or infrastructure tool.

Return JSON with exactly these fields:
{
  "campaign_strategy": "3-4 sentence overall campaign strategy",
  "message_strategy": "3-4 sentences: how outreach messages should open, argue and close",
  "offer_positioning": "2-3 sentences: how to position the offer against alternatives",
  "primary_persona": {"title": "...", "department": "...", "seniority": "...", "cares_about": ["..."], "objections": ["..."]},
  "secondary_persona": {"title": "...", "department": "...", "seniority": "...", "cares_about": ["..."], "objections": ["..."]},
  "buying_journey": [{"stage": "...", "buyer_state": "...", "our_move": "..."} for 3-5 stages]
}`, profileBrief(profile), answers)

			if err := s.completeJSON(ctx, system, user, &strategy); err != nil {
				return nil, err
			}

			s.stage(jobID, "save", "Saving strategy…", 85)
			strategyJSON, _ := json.Marshal(strategy)
			if err := s.store.SetCampaignStrategy(ctx, req.CampaignID, strategyJSON); err != nil {
				return nil, err
			}
			return strategy, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// ─── Step 3 - AI ICP generation ──────────────────────────────────────────────

func (s *server) handleICPGenerate(w http.ResponseWriter, r *http.Request) {
	var req campaignJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "load", Label: "Loading campaign strategy"},
		{Key: "icp", Label: "Generating your ideal customer profile"},
		{Key: "save", Label: "Saving ICP"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "icp_generate", stages, 5*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "load", "Loading campaign strategy…", 10)
			profile, answers, err := s.loadCampaignContext(ctx, req.CampaignID)
			if err != nil {
				return nil, err
			}
			s.stage(jobID, "icp", "Generating buyer personas, targeting and signals…", 35)

			var icp generatedICP
			system := "You are a B2B targeting expert. Respond with a single JSON object only - no prose, no markdown."
			user := fmt.Sprintf(`Generate a tight Ideal Customer Profile for Clay + intent signals.

BUSINESS:
%s

CAMPAIGN:
%s

CRITICAL (title-only ICPs fail — real production failures):
  1) Titles alone match wrong companies. "AI founder" matched Folio (slides), INVARIANCE (governance),
     Octopus AI (finance) for a GPU/infra product — none burn GPUs. Always add need_triggers.
  2) Need trigger = company condition that creates product demand (not a job title).
     GPU cloud → "trains or hosts own models / runs GPU inference".
     Consent/compliance tool for agencies → "builds client websites" not bare "DPO / CPO".
  3) Competitors are NOT leads. Same product category founders must go in competitors[], never job_titles alone.
  Ask: "Would this COMPANY actually buy our product?" not "Does the person sound like a buyer?"

RULES:
- job_titles = who holds budget (4-8 exact titles). Necessary but NEVER sufficient alone.
- end_markets (REQUIRED, 2-5): who the ideal COMPANY sells to / serves, or their business model.
  e.g. "AI labs training foundation models", "web agencies shipping client sites", "B2B SaaS with outbound teams".
  NOT job titles. NOT "AI startups" alone without what they do.
- need_triggers (REQUIRED, 2-6): conditions on the company that make them a real buyer of THIS product.
  e.g. "trains or fine-tunes models in-house", "hosts inference on own GPUs", "builds websites for clients".
  WRONG: only "uses AI" or only "privacy-conscious". RIGHT: concrete work that creates the need.
- competitors (REQUIRED, 3-8): brand names or LinkedIn company URLs in the SAME product category.
  People at these companies must never become leads (same-category drop).
- industries: 3-5 short sector LABELS for Clay filters (e.g. "B2B SaaS", "Developer Tools").
  Long framing goes in industry_entries.buyer_framing, not industries[].
- industry_entries (REQUIRED, one per industries[] label): requires_software_buyer + buyer_framing.
  Vendor vs operator: pure operators (loan servicer, hospital) are NOT SaaS-tool buyers.
- company_sizes: Startup, SMB, Mid Market, Enterprise only (prefer SMB + Mid Market). NO employee_min/max.
- regions: 2-4 CONCRETE countries. NEVER Global/Worldwide alone.
- job_change_max_days: always 150.
- buying_signals MUST start with: "job_change", "hiring" then optional short extras.
- keywords: 6-10 buyer pain phrases (not product feature names).
- exclusions: titles/roles to skip (intern, student, recruiter) plus any non-buyer company types.

PEOPLE DISCOVERY (these decide who we actually go find on LinkedIn — the fields
above only decide which COMPANIES qualify. Optimize these for RECALL: a narrow
list returns nobody, and the company gates above already remove wrong-fit):
- target_buyers (3-6): buyer persona summaries covering the economic buyer who
  writes the check, the day-to-day owner of the problem, and the champion.
- buyer_titles (8-15): real LinkedIn job titles for people whose job needs this
  product. Cover every angle — economic buyers, day-to-day owners of the
  problem, adjacent functions that inherit the pain, and common variants
  (Head of X, VP X, Director of X, X Manager, and Founder/Owner when SMB).
  Prefer titles that OWN the pain over generic executives. Never fewer than 8.
- pain_points (4-8): short pain phrases written the way a prospect would post
  them on LinkedIn, in their words — not our product framing.
- search_keywords (8-14): LinkedIn people-search keywords and short phrases,
  1-3 words each, that surface people whose jobs need this product (role words,
  problem phrases, tooling context). Never pack title+industry+location into one
  keyword. Never use our own brand name.

Return JSON with exactly these fields:
{
  "buyer_personas": [{"title":"...","department":"...","seniority":"...","why":"ties title to need_trigger"} 2-3],
  "job_titles": ["..."],
  "end_markets": ["AI companies that train or host their own models"],
  "need_triggers": ["trains or fine-tunes models in-house", "runs self-hosted GPU inference"],
  "industries": ["B2B SaaS", "Developer Tools"],
  "industry_entries": [
    {
      "industry": "B2B SaaS",
      "buyer_framing": "B2B SaaS / AI product cos that train or host models (not pure API wrappers)",
      "requires_software_buyer": false,
      "note": "Need trigger is model training/hosting, not title alone"
    }
  ],
  "company_sizes": ["SMB","Mid Market"],
  "company_types": ["B2B SaaS"],
  "regions": ["United States","United Kingdom"],
  "job_change_max_days": 150,
  "exclusions": ["intern","student","recruiter","staffing agency"],
  "competitors": ["CompetitorBrandA", "CompetitorBrandB"],
  "keywords": ["..."],
  "buying_signals": ["job_change","hiring"],
  "target_buyers": ["VP Engineering who owns the GPU budget", "ML platform lead who runs training jobs"],
  "buyer_titles": ["Head of ML Infrastructure","VP Engineering","Director of ML Platform","ML Platform Manager","Head of AI","Founder","CTO","Director of Infrastructure"],
  "pain_points": ["our GPU bill is out of control","training runs keep getting preempted","can't get enough H100 capacity"],
  "search_keywords": ["ML infrastructure","GPU cluster","model training","inference costs","MLOps","AI platform"]
}`, profileBrief(profile), answers)

			if err := s.completeJSON(ctx, system, user, &icp); err != nil {
				return nil, err
			}
			// Harden for Clay / UI regardless of model drift.
			hardenGeneratedICP(&icp)

			s.stage(jobID, "save", "Saving ICP…", 85)
			icpJSON, _ := json.Marshal(icp)
			err = s.store.SetCampaignICP(ctx, req.CampaignID, icpJSON,
				icp.Industries, icp.CompanySizes, icp.Regions, icp.JobTitles, icp.BuyingSignals)
			if err != nil {
				return nil, err
			}
			return icp, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// generatedICP is the onboarding ICP JSON shape (mirrors frontend ICPDraft).
type generatedICP struct {
	BuyerPersonas    []map[string]any        `json:"buyer_personas"`
	JobTitles        []string                `json:"job_titles"`
	// EndMarkets = who the ideal company sells to / business model (not titles).
	EndMarkets []string `json:"end_markets,omitempty"`
	// NeedTriggers = company conditions that create product demand.
	NeedTriggers     []string                `json:"need_triggers,omitempty"`
	Industries       []string                `json:"industries"`
	IndustryEntries  []campaignIndustryEntry `json:"industry_entries,omitempty"`
	CompanySizes     []string                `json:"company_sizes"`
	CompanyTypes     []string                `json:"company_types"`
	Regions          []string                `json:"regions"`
	Exclusions       []string                `json:"exclusions"`
	Competitors      []string                `json:"competitors"`
	Keywords         []string                `json:"keywords"`
	BuyingSignals    []string                `json:"buying_signals"`
	JobChangeMaxDays int                     `json:"job_change_max_days"`

	// ── Omentir-parity buyer-discovery fields ───────────────────────────────
	// The fields above describe which COMPANIES qualify; these describe which
	// PEOPLE to go find, and are what the Unipile people-search engine plans
	// from. JobTitles (4-8 budget holders) stays the company-gate title list;
	// BuyerTitles is the wider search list that actually returns people.

	// TargetBuyers: 3-6 persona summaries spanning economic buyer, day-to-day
	// user, and champion.
	TargetBuyers []string `json:"target_buyers,omitempty"`
	// BuyerTitles: 8-15 real LinkedIn job titles for people whose job needs
	// this product, including seniority variants.
	BuyerTitles []string `json:"buyer_titles,omitempty"`
	// PainPoints: 4-8 pain phrases written the way a prospect would post them
	// on LinkedIn (not the way we describe our product).
	PainPoints []string `json:"pain_points,omitempty"`
	// SearchKeywords: 8-14 LinkedIn people-search phrases, 1-3 words each.
	// Distinct from Keywords, which are Clay company-filter pain phrases.
	SearchKeywords []string `json:"search_keywords,omitempty"`
}

// campaignIndustryEntry mirrors campaign.IndustryEntry in the ICP JSON blob.
type campaignIndustryEntry struct {
	Industry              string `json:"industry"`
	BuyerFraming          string `json:"buyer_framing,omitempty"`
	RequiresSoftwareBuyer *bool  `json:"requires_software_buyer,omitempty"`
	Note                  string `json:"note,omitempty"`
}

// hardenGeneratedICP enforces Clay-ready fields so the UI always shows a valid ICP.
func hardenGeneratedICP(icp *generatedICP) {
	if icp == nil {
		return
	}
	// Drop vague regions.
	var regions []string
	for _, r := range icp.Regions {
		low := strings.ToLower(strings.TrimSpace(r))
		switch low {
		case "", "global", "worldwide", "anywhere", "all", "world", "international":
			continue
		default:
			regions = append(regions, strings.TrimSpace(r))
		}
	}
	if len(regions) == 0 {
		regions = []string{"United States", "United Kingdom", "Canada"}
	}
	icp.Regions = regions

	if len(icp.JobTitles) == 0 {
		// Pull from personas if model omitted titles.
		for _, p := range icp.BuyerPersonas {
			if t, ok := p["title"].(string); ok && strings.TrimSpace(t) != "" {
				icp.JobTitles = append(icp.JobTitles, strings.TrimSpace(t))
			}
		}
	}
	if len(icp.JobTitles) == 0 {
		icp.JobTitles = []string{"Founder", "CTO", "VP Engineering"}
	}

	// Normalize industries + industry_entries (sector labels vs buyer framing).
	hardenIndustryEntries(icp)

	if len(icp.Industries) == 0 {
		icp.Industries = []string{"SaaS", "Developer Tools"}
	}
	if len(icp.CompanySizes) == 0 {
		icp.CompanySizes = []string{"SMB", "Mid Market"}
	}
	if icp.JobChangeMaxDays <= 0 || icp.JobChangeMaxDays > 365 {
		icp.JobChangeMaxDays = 150
	}
	// Priority signals first.
	priority := []string{"job_change", "hiring"}
	seen := map[string]bool{}
	var signals []string
	for _, s := range priority {
		signals = append(signals, s)
		seen[s] = true
	}
	for _, s := range icp.BuyingSignals {
		s = strings.TrimSpace(s)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		signals = append(signals, s)
	}
	icp.BuyingSignals = signals
	if len(icp.Exclusions) == 0 {
		icp.Exclusions = []string{"intern", "student", "recruiter"}
	}
	// Need triggers + end markets: drop empties; keep model output when present.
	icp.NeedTriggers = cleanStringList(icp.NeedTriggers)
	icp.EndMarkets = cleanStringList(icp.EndMarkets)
	icp.Competitors = cleanStringList(icp.Competitors)
	// If model forgot need/end, seed weak but non-empty defaults from product
	// keywords so the UI and qualify gate have something to edit/enforce.
	if len(icp.NeedTriggers) == 0 {
		icp.NeedTriggers = []string{
			"company work matches product value prop (edit: add concrete need trigger)",
		}
	}
	if len(icp.EndMarkets) == 0 {
		icp.EndMarkets = []string{
			"companies that would actually buy this product (edit: name end market)",
		}
	}
	// Buyer-discovery fields (people search) — backfilled from the company-gate
	// fields so a model that skips them still yields a searchable plan.
	hardenBuyerDiscovery(icp)

	// Merge competitor brands into exclusions for dual path (qualify checks both).
	seenEx := map[string]bool{}
	for _, e := range icp.Exclusions {
		seenEx[strings.ToLower(strings.TrimSpace(e))] = true
	}
	for _, c := range icp.Competitors {
		low := strings.ToLower(strings.TrimSpace(c))
		if low == "" || seenEx[low] || strings.Contains(low, "linkedin.com") {
			continue
		}
		// Brand-only lines into exclusions for company-name block.
		if !strings.HasPrefix(low, "http") {
			icp.Exclusions = append(icp.Exclusions, strings.TrimSpace(c))
			seenEx[low] = true
		}
	}
}

// minBuyerTitles mirrors Omentir's "never fewer than 8" rule: a narrow title
// list is the single most common reason a people search returns nobody.
const minBuyerTitles = 8

// seniorityPrefixes expand one seed title into the variants people actually put
// in their LinkedIn headlines.
var seniorityPrefixes = []string{"Head of", "VP of", "Director of", "Manager of"}

// hardenBuyerDiscovery fills the people-search fields from the company-gate
// fields when the model omits or under-delivers them. It never overwrites usable
// model output — it only backfills, so a good generation passes through intact.
func hardenBuyerDiscovery(icp *generatedICP) {
	if icp == nil {
		return
	}

	icp.TargetBuyers = cleanStringList(icp.TargetBuyers)
	icp.BuyerTitles = cleanStringList(icp.BuyerTitles)
	icp.PainPoints = cleanStringList(icp.PainPoints)
	icp.SearchKeywords = cleanStringList(icp.SearchKeywords)

	// Personas already describe the buyer in prose; reuse them rather than
	// inventing a second, thinner description.
	if len(icp.TargetBuyers) == 0 {
		for _, p := range icp.BuyerPersonas {
			title, _ := p["title"].(string)
			why, _ := p["why"].(string)
			switch {
			case strings.TrimSpace(title) != "" && strings.TrimSpace(why) != "":
				icp.TargetBuyers = append(icp.TargetBuyers,
					strings.TrimSpace(title)+" — "+strings.TrimSpace(why))
			case strings.TrimSpace(title) != "":
				icp.TargetBuyers = append(icp.TargetBuyers, strings.TrimSpace(title))
			}
		}
		icp.TargetBuyers = cleanStringList(icp.TargetBuyers)
	}

	// Seed from the budget-holder titles, then widen with seniority variants
	// until the 8-title floor is met.
	if len(icp.BuyerTitles) < minBuyerTitles {
		seeds := icp.BuyerTitles
		if len(seeds) == 0 {
			seeds = icp.JobTitles
		}
		widened := append([]string{}, icp.BuyerTitles...)
		widened = append(widened, icp.JobTitles...)
		for _, seed := range seeds {
			fn := bareFunction(seed)
			if fn == "" {
				continue
			}
			for _, pfx := range seniorityPrefixes {
				widened = append(widened, pfx+" "+fn)
			}
		}
		// SMB buyers are usually the founder, so these are a real backstop
		// rather than filler.
		widened = append(widened, "Founder", "Co-Founder", "CEO", "Owner")
		icp.BuyerTitles = cleanStringList(widened)
	}

	// Buyer-phrased pains: the Clay `keywords` list is already pain phrasing,
	// so it is the closest available source.
	if len(icp.PainPoints) == 0 {
		icp.PainPoints = cleanStringList(icp.Keywords)
	}

	// People-search phrases: derive from the bare function words of the buyer
	// titles (short, 1-3 words, which is what LinkedIn search wants) plus the
	// pain phrases.
	if len(icp.SearchKeywords) == 0 {
		var kw []string
		for _, t := range icp.BuyerTitles {
			if fn := bareFunction(t); fn != "" {
				kw = append(kw, fn)
			}
		}
		kw = append(kw, icp.PainPoints...)
		kw = append(kw, icp.Industries...)
		icp.SearchKeywords = cleanStringList(kw)
	}
	if len(icp.SearchKeywords) > 14 {
		icp.SearchKeywords = icp.SearchKeywords[:14]
	}
}

// bareFunction strips a leading seniority prefix from a title so "Head of
// Sales" yields "Sales", which is what expands and searches cleanly.
func bareFunction(title string) string {
	t := strings.TrimSpace(title)
	low := strings.ToLower(t)
	for _, pfx := range []string{
		"head of ", "vp of ", "vice president of ", "vp ", "director of ",
		"director ", "manager of ", "manager, ", "manager ", "lead ",
		"chief ", "senior ", "sr. ", "sr ",
	} {
		if strings.HasPrefix(low, pfx) {
			return strings.TrimSpace(t[len(pfx):])
		}
	}
	return t
}

func cleanStringList(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		low := strings.ToLower(s)
		if seen[low] {
			continue
		}
		seen[low] = true
		out = append(out, s)
	}
	return out
}

// hardenIndustryEntries keeps industries[] as short sector labels for Clay
// filters, and ensures industry_entries has requires_software_buyer (+ framing).
func hardenIndustryEntries(icp *generatedICP) {
	if icp == nil {
		return
	}

	// If the model put framing sentences into industries[], strip them into entries.
	var labels []string
	labelSeen := map[string]bool{}
	for _, raw := range icp.Industries {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		label := sectorLabelFromIndustryString(raw)
		if label == "" {
			continue
		}
		low := strings.ToLower(label)
		if labelSeen[low] {
			continue
		}
		labelSeen[low] = true
		labels = append(labels, label)

		// Seed entry from long string if model skipped industry_entries.
		if len(raw) > len(label)+8 && !hasIndustryEntry(icp.IndustryEntries, label) {
			req := true
			if softwareNativeIndustryLabel(label) {
				req = false
			}
			icp.IndustryEntries = append(icp.IndustryEntries, campaignIndustryEntry{
				Industry:              label,
				BuyerFraming:          raw,
				RequiresSoftwareBuyer: &req,
			})
		}
	}

	// Entries may be the only source of labels.
	for _, e := range icp.IndustryEntries {
		label := sectorLabelFromIndustryString(e.Industry)
		if label == "" {
			continue
		}
		low := strings.ToLower(label)
		if labelSeen[low] {
			continue
		}
		labelSeen[low] = true
		labels = append(labels, label)
	}
	icp.Industries = labels

	// Ensure every label has an entry with a requires_software_buyer default.
	byLabel := map[string]campaignIndustryEntry{}
	for _, e := range icp.IndustryEntries {
		label := sectorLabelFromIndustryString(e.Industry)
		if label == "" {
			continue
		}
		e.Industry = label
		if e.RequiresSoftwareBuyer == nil {
			req := !softwareNativeIndustryLabel(label)
			e.RequiresSoftwareBuyer = &req
		}
		if strings.TrimSpace(e.BuyerFraming) == "" {
			if *e.RequiresSoftwareBuyer {
				e.BuyerFraming = label + " companies looking to adopt SaaS/automation tools"
			} else {
				e.BuyerFraming = label + " companies"
			}
		}
		byLabel[strings.ToLower(label)] = e
	}
	for _, label := range icp.Industries {
		low := strings.ToLower(label)
		if _, ok := byLabel[low]; ok {
			continue
		}
		req := !softwareNativeIndustryLabel(label)
		framing := label + " companies"
		if req {
			framing = label + " companies looking to adopt SaaS/automation tools"
		}
		byLabel[low] = campaignIndustryEntry{
			Industry:              label,
			BuyerFraming:          framing,
			RequiresSoftwareBuyer: &req,
		}
	}
	out := make([]campaignIndustryEntry, 0, len(icp.Industries))
	for _, label := range icp.Industries {
		if e, ok := byLabel[strings.ToLower(label)]; ok {
			out = append(out, e)
		}
	}
	icp.IndustryEntries = out
}

func hasIndustryEntry(entries []campaignIndustryEntry, label string) bool {
	low := strings.ToLower(strings.TrimSpace(label))
	for _, e := range entries {
		if strings.ToLower(strings.TrimSpace(e.Industry)) == low {
			return true
		}
	}
	return false
}

// sectorLabelFromIndustryString pulls a short sector label out of either a bare
// label or a long buyer-framing sentence.
func sectorLabelFromIndustryString(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Already a short label.
	if len(s) <= 40 && !strings.Contains(strings.ToLower(s), "looking to") &&
		!strings.Contains(strings.ToLower(s), "that buy") &&
		!strings.Contains(strings.ToLower(s), "companies that") {
		return s
	}
	// "Financial Services companies looking to adopt…" → Financial Services
	low := strings.ToLower(s)
	for _, sep := range []string{" companies looking", " companies that", " company that", " orgs that", " organizations that"} {
		if i := strings.Index(low, sep); i > 0 {
			return strings.TrimSpace(s[:i])
		}
	}
	// First comma-separated segment if still long.
	if i := strings.Index(s, ","); i > 0 && i < 40 {
		return strings.TrimSpace(s[:i])
	}
	if len(s) > 48 {
		return strings.TrimSpace(s[:48])
	}
	return s
}

// softwareNativeIndustryLabel is true for labels that already imply a tech/software company.
func softwareNativeIndustryLabel(label string) bool {
	low := strings.ToLower(strings.TrimSpace(label))
	natives := []string{
		"saas", "b2b saas", "software", "software development", "developer tools",
		"devtools", "dev tools", "technology", "tech", "fintech", "martech",
		"salestech", "sales tech", "hrtech", "edtech", "healthtech", "insurtech",
		"artificial intelligence", "ai", "machine learning", "cybersecurity",
		"information technology", "it services", "cloud", "platform",
		"enterprise software", "internet",
	}
	for _, n := range natives {
		if low == n || strings.Contains(low, n) {
			return true
		}
	}
	return false
}

// loadCampaignContext loads the campaign row and its business profile, and
// renders the campaign answers (goal, tone, pains, strategy so far) as prompt
// context.
func (s *server) loadCampaignContext(ctx context.Context, campaignID string) (*business.BusinessProfile, string, error) {
	cfg, profileID, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return nil, "", err
	}
	if profileID == "" {
		return nil, "", fmt.Errorf("campaign %s has no business profile", campaignID)
	}
	profile, err := s.store.GetBusinessProfile(ctx, profileID)
	if err != nil {
		return nil, "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Name: %s\nGoal: %s\n", cfg.Metadata.Name, cfg.Goal)
	if cfg.CommunicationStyle != "" {
		fmt.Fprintf(&b, "Tone: %s\n", cfg.CommunicationStyle)
	}
	if len(cfg.IdealCustomer.Industries) > 0 {
		fmt.Fprintf(&b, "Industries: %s\n", strings.Join(cfg.IdealCustomer.Industries, ", "))
	}
	if len(cfg.IdealCustomer.Countries) > 0 {
		fmt.Fprintf(&b, "Countries: %s\n", strings.Join(cfg.IdealCustomer.Countries, ", "))
	}
	if len(cfg.DecisionMakerRoles) > 0 {
		fmt.Fprintf(&b, "Decision maker roles: %s\n", strings.Join(cfg.DecisionMakerRoles, ", "))
	}
	if cfg.CustomInstructions != "" {
		fmt.Fprintf(&b, "Founder notes: %s\n", cfg.CustomInstructions)
	}

	// Who is SENDING. Fenced and labelled because it is easy to misread as
	// targeting: a user whose own job is "Recruiter" is not asking to target
	// recruiters, and a "Just me" team is not a signal to target solo founders.
	if q := s.store.GetOnboardingQuestions(ctx, campaignID); !q.Empty() {
		b.WriteString("\nABOUT THE SENDER (their own team — NOT the target buyer.\n")
		b.WriteString("Use this only for tone, framing and credibility. NEVER derive\n")
		b.WriteString("target titles, industries or company sizes from it):\n")
		if q.Role != "" {
			fmt.Fprintf(&b, "  Their job: %s\n", q.Role)
		}
		if q.CompanySize != "" {
			fmt.Fprintf(&b, "  Their team size: %s\n", q.CompanySize)
		}
		if q.Goal != "" {
			fmt.Fprintf(&b, "  What they want from this: %s\n", q.Goal)
		}
	}
	return profile, b.String(), nil
}
