package main

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

func testCampaignConfig() *campaign.CampaignConfig {
	cfg := &campaign.CampaignConfig{
		DecisionMakerRoles: []string{"CTO"},
		CompetitorURLs:     []string{"https://linkedin.com/company/rival"},
	}
	cfg.IdealCustomer = campaign.IdealCustomer{
		Industries:     []string{"B2B SaaS"},
		Countries:      []string{"United States"},
		NeedTriggers:   []string{"trains models in-house"},
		EndMarkets:     []string{"AI labs"},
		TargetBuyers:   []string{"VP Eng who owns the GPU budget"},
		BuyerTitles:    []string{"Head of ML Infrastructure", "VP Engineering"},
		PainPoints:     []string{"our GPU bill is out of control"},
		SearchKeywords: []string{"ML infrastructure", "GPU cluster"},
	}
	return cfg
}

// The wider buyer_titles list must lead the search, with the narrow
// budget-holder roles folded in rather than replacing it.
func TestBuildUnipilePlanInputPrefersBuyerTitles(t *testing.T) {
	in := buildUnipilePlanInput(testCampaignConfig(), &business.BusinessProfile{
		Name:        "Acme",
		Description: "GPU cloud",
		WebsiteURL:  "acme.com",
	})

	if len(in.SeedTitles) != 3 {
		t.Errorf("seed titles = %v, want the 2 buyer titles + CTO", in.SeedTitles)
	}
	if in.SeedTitles[0] != "Head of ML Infrastructure" {
		t.Errorf("buyer titles should lead, got %v", in.SeedTitles)
	}
	if in.Product.CompanyName != "Acme" {
		t.Errorf("product company = %q, want Acme (its employees must score 0)", in.Product.CompanyName)
	}
	if !strings.Contains(in.Product.ICPSummary, "trains models in-house") {
		t.Errorf("ICP summary missing need triggers: %q", in.Product.ICPSummary)
	}
}

// Need triggers and end markets are what separate a real buyer from a title
// match, so they must reach the planner prompt.
func TestProspectPromptCarriesCompanyGates(t *testing.T) {
	got := prospectPrompt(testCampaignConfig())

	for _, want := range []string{
		"trains models in-house",
		"AI labs",
		"our GPU bill is out of control",
		"ML infrastructure",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prospect prompt missing %q:\n%s", want, got)
		}
	}
}

func TestProspectPromptEmptyConfigIsSafe(t *testing.T) {
	if got := prospectPrompt(nil); got != "" {
		t.Errorf("prompt for nil config = %q, want empty", got)
	}
	if got := prospectPrompt(&campaign.CampaignConfig{}); got != "" {
		t.Errorf("prompt for empty config = %q, want empty", got)
	}
}

// The engine keys candidates by provider id, then "pi:<slug>", then "url:<url>".
// We only hold URLs, so both derivable forms must be emitted — a url-only set
// would silently never match and the exclusion would be a no-op.
func TestExcludeKeysCoverSlugAndURLForms(t *testing.T) {
	keys := excludeKeysFromLinkedInURLs(map[string]struct{}{
		"https://www.linkedin.com/in/jane-doe": {},
	})

	if _, ok := keys["url:https://www.linkedin.com/in/jane-doe"]; !ok {
		t.Errorf("missing url form: %v", keys)
	}
	if _, ok := keys["pi:jane-doe"]; !ok {
		t.Errorf("missing pi: form; exclusion would not match search results: %v", keys)
	}
}

func TestExcludeKeysSkipsUnusableURLs(t *testing.T) {
	keys := excludeKeysFromLinkedInURLs(map[string]struct{}{"": {}, "   ": {}})
	if len(keys) != 0 {
		t.Errorf("blank URLs produced keys: %v", keys)
	}
}

// A qualified lead must carry its LLM score into the warm-lead write, or the
// keyword heuristic silently overwrites the real judgement.
func TestSignalFromQualifiedLeadCarriesScore(t *testing.T) {
	sig := signalFromQualifiedLead("camp-1", unipileengine.QualifiedLead{
		Profile: unipile.Profile{
			Name:        "Jane Doe",
			Headline:    "Head of ML Infrastructure",
			Company:     "Acme",
			LinkedInURL: "https://www.linkedin.com/in/jane-doe",
		},
		FitScore:      82,
		ScoreReasons:  []string{"Owns GPU capacity planning"},
		PrimarySignal: unipileengine.SignalPostComment,
		LeadReason:    "Complained about GPU costs",
	})

	if sig.FitScore != 82 {
		t.Errorf("fit score = %d, want 82", sig.FitScore)
	}
	if len(sig.ScoreReasons) != 1 {
		t.Errorf("score reasons = %v, want 1", sig.ScoreReasons)
	}
	if !sig.ICPMatch {
		t.Error("ICPMatch false; UpsertWarmLeadFromSignal would drop the lead")
	}
	if sig.TextSnippet != "Complained about GPU costs" {
		t.Errorf("snippet = %q, want the lead reason", sig.TextSnippet)
	}
	if len(sig.SourceTags) != 1 || sig.SourceTags[0] != "unipile" {
		t.Errorf("source tags = %v, want [unipile]", sig.SourceTags)
	}
}

// With no lead reason and no summary, the snippet falls back to how the person
// was found rather than going blank.
func TestSignalFromQualifiedLeadFallsBackToSignalLabel(t *testing.T) {
	sig := signalFromQualifiedLead("camp-1", unipileengine.QualifiedLead{
		Profile:       unipile.Profile{Name: "Jane", LinkedInURL: "https://linkedin.com/in/jane"},
		PrimarySignal: unipileengine.SignalProfileSearch,
	})

	if sig.TextSnippet != "Matched a target job title" {
		t.Errorf("snippet = %q, want the signal label", sig.TextSnippet)
	}
}

// The company gate must carry over the ICP's competitor and exclusion blocks,
// or people at competitors become leads.
func TestCriteriaFromCampaignCarriesGates(t *testing.T) {
	cfg := testCampaignConfig()
	cfg.Exclusions.Competitors = []string{"RivalCorp"}
	cfg.Exclusions.Keywords = []string{"intern"}

	c := leads.CriteriaFromCampaign(cfg)

	if len(c.NeedTriggers) != 1 || c.NeedTriggers[0] != "trains models in-house" {
		t.Errorf("need triggers = %v", c.NeedTriggers)
	}
	if len(c.EndMarkets) != 1 {
		t.Errorf("end markets = %v", c.EndMarkets)
	}
	// Both the competitor URL and the brand name must block.
	joined := strings.Join(c.Competitors, " ")
	if !strings.Contains(joined, "rival") || !strings.Contains(joined, "RivalCorp") {
		t.Errorf("competitors = %v, want both the URL and the brand", c.Competitors)
	}
	if len(c.Exclusions) != 1 || c.Exclusions[0] != "intern" {
		t.Errorf("exclusions = %v", c.Exclusions)
	}
	// Titles come from the wide buyer list, not the narrow budget-holder list.
	if len(c.TargetTitles) != 2 {
		t.Errorf("target titles = %v, want the buyer titles", c.TargetTitles)
	}
}

func TestCriteriaFromCampaignNilIsSafe(t *testing.T) {
	if c := leads.CriteriaFromCampaign(nil); c.JobChangeMaxDays != 150 {
		t.Errorf("nil config gave JobChangeMaxDays = %d, want the 150 default", c.JobChangeMaxDays)
	}
}

// The gate reads leads.PersonLead; the adapter must not drop the fields the
// company checks depend on.
func TestPersonLeadForGateKeepsCompanyFields(t *testing.T) {
	got := personLeadForGate(signalstore.Signal{
		PersonName:         "Jane",
		PersonTitle:        "Head of ML",
		CompanyName:        "Acme",
		CompanyDomain:      "acme.com",
		CompanyDescription: "trains models in-house",
		CompanyIndustry:    "B2B SaaS",
		PersonLinkedInURL:  "https://linkedin.com/in/jane",
	})

	if got.CompanyDescription != "trains models in-house" {
		t.Errorf("About dropped; the need-trigger check is fail-closed and would reject everything")
	}
	if got.CompanyName != "Acme" || got.CompanyDomain != "acme.com" {
		t.Errorf("company identity dropped: %+v", got)
	}
}
