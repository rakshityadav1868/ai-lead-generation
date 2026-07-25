package main

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine"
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
