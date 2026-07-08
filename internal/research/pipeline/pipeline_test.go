package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	msearch "github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/analyze"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/memory"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/verdict"
)

// ─── fakes ───────────────────────────────────────────────────────────────────

type fakeProber struct{ dead map[string]bool }

func (f *fakeProber) Probe(_ context.Context, website string) gather.ProbeResult {
	if f.dead[website] {
		return gather.ProbeResult{Alive: false, Liveness: gather.LivenessDead, Reason: "unreachable"}
	}
	return gather.ProbeResult{Alive: true, Liveness: gather.LivenessAlive}
}

type fakeFetcher struct{ pages map[string]*gather.FetchedPage }

func (f *fakeFetcher) Fetch(_ context.Context, url string) (*gather.FetchedPage, error) {
	if page, ok := f.pages[url]; ok {
		return page, nil
	}
	return nil, fmt.Errorf("fetch %s: not found", url)
}

type fakeSearcher struct{ results map[string][]msearch.Result }

func (f *fakeSearcher) Search(query string) ([]msearch.Result, error) {
	for substr, res := range f.results {
		if strings.Contains(query, substr) {
			return res, nil
		}
	}
	return nil, nil
}

// fakeArbiter approves everything it sees, citing the real evidence it was
// given — the contract and verifier decide whether that approval stands.
type fakeArbiter struct{ calls int }

func (f *fakeArbiter) Assess(_ context.Context, d research.CompanyDossier, _ ltypes.PlannerStrategy,
	_ []research.Finding, topEvidence []research.EvidenceRecord) (*verdict.Assessment, error) {
	f.calls++
	var allIDs []string
	for _, ev := range topEvidence {
		allIDs = append(allIDs, ev.ID)
	}
	return &verdict.Assessment{
		ExecutiveSummary: d.Name + " looks like a strong fit.",
		DimensionAssessments: []verdict.DimensionClaim{
			{Dimension: "identity", Assessment: "aligned", Claim: "verified", EvidenceIDs: allIDs},
			{Dimension: "scale", Assessment: "aligned", Claim: "in range", EvidenceIDs: allIDs},
			{Dimension: "business_model", Assessment: "aligned", Claim: "saas", EvidenceIDs: allIDs},
			{Dimension: "technology", Assessment: "aligned", Claim: "uses react", EvidenceIDs: allIDs},
		},
		BuyingSignals:    []research.CitedStatement{{Statement: "hiring", EvidenceIDs: allIDs}},
		ApprovalArgument: &research.CitedStatement{Statement: "overwhelming fit", EvidenceIDs: allIDs},
		Recommendation:   "APPROVE",
	}, nil
}

// ─── fixtures ────────────────────────────────────────────────────────────────

const rulesetJSON = `{
  "employee_ranges": [{"min": 11, "max": 500}],
  "geographies": {"allow": ["united states"], "block": []},
  "industries": {"allow": ["software"], "block": []},
  "business_models": {"allow": ["saas"], "block": ["agency", "consultancy"]},
  "technologies": ["react"],
  "funding_stages": [],
  "negative_keywords": [],
  "required_dimensions": ["identity", "scale", "business_model", "technology"]
}`

func fixturePlan() *ltypes.PlannerStrategy {
	return &ltypes.PlannerStrategy{
		BusinessUnderstanding: ltypes.BusinessUnderstanding{Sells: "developer tools"},
		CustomerUnderstanding: ltypes.CustomerUnderstanding{PrimaryICP: "US SaaS 11-500", EmployeeSizes: "11-500", Geographies: "United States"},
	}
}

func fixtureDossiers() []research.CompanyDossier {
	return []research.CompanyDossier{
		{
			ID: "acme", CandidateNodeID: candidateNode("acme"), Name: "Acme",
			Website: "https://acme.io", WebsiteDomain: "acme.io",
			Industry: "Software Development", EmployeeCount: "51-200 employees",
			Location: "San Francisco, United States", DiscoveryDecision: "HOT_LEAD",
			DiscoveryEvidence: []research.EvidenceRecord{{
				ID: "ev_disc_acme", URL: "https://linkedin.com/posts/acme-1", Domain: "linkedin.com",
				Snippet: "Acme is scaling its react platform", Tier: research.Tier1,
				TaskID: "discovery", RetrievedAt: time.Now(),
			}},
		},
		{
			ID: "adshop", CandidateNodeID: candidateNode("adshop"), Name: "AdShop",
			Website: "https://adshop.example", WebsiteDomain: "adshop.example",
			EmployeeCount: "11-50 employees", Location: "New York, United States",
			About: "We are a full-service marketing agency", DiscoveryDecision: "QUALIFIED",
		},
		{
			ID: "deadco", CandidateNodeID: candidateNode("deadco"), Name: "DeadCo",
			Website: "https://deadco.example", WebsiteDomain: "deadco.example",
			EmployeeCount: "11-50 employees", Location: "Austin, United States",
			DiscoveryDecision: "QUALIFIED",
		},
		{
			ID: "thinco", CandidateNodeID: candidateNode("thinco"), Name: "ThinCo",
			Website: "https://thinco.example", WebsiteDomain: "thinco.example",
			EmployeeCount: "51-200 employees", Location: "Denver, United States",
			DiscoveryDecision: "QUALIFIED",
		},
	}
}

func candidateNode(id string) string {
	return graph.GenerateNodeID(graph.NodeTypeCandidateCompany, id)
}

func fixtureGraph(dossiers []research.CompanyDossier) *graph.KnowledgeGraph {
	g := graph.NewKnowledgeGraph("https://vendor.example")
	for _, d := range dossiers {
		g.AddNode(&graph.Node{
			ID: d.CandidateNodeID, Type: graph.NodeTypeCandidateCompany,
			Value: d.Name, CanonicalName: d.Name, Confidence: 80,
			CreatedAt: time.Now(), UpdatedAt: time.Now(),
		})
	}
	return g
}

func fixturePipeline(t *testing.T, dir string, arbiter verdict.Arbiter) *Pipeline {
	t.Helper()
	mock := llm.NewMockProvider()
	mock.Responses["ICP Rule Compiler"] = rulesetJSON

	cfg := research.DefaultConfig(mock)
	cfg.ModelName = "mock-model"
	cfg.StateDir = dir
	cfg.CompanyWorkers = 2
	cfg.MaxLLMCalls = 10

	return &Pipeline{
		Cfg:    cfg,
		Prober: &fakeProber{dead: map[string]bool{"https://deadco.example": true}},
		Executor: &gather.Executor{
			Fetcher: &fakeFetcher{pages: map[string]*gather.FetchedPage{
				"https://acme.io": {
					URL: "https://acme.io", Title: "Acme",
					Markdown: "Acme builds SaaS developer tools with react. We're hiring engineers.",
					Links: []string{
						"https://acme.io/pricing", "https://acme.io/about",
						"https://acme.io/customers", "https://acme.io/careers",
					},
				},
				"https://acme.io/pricing":   {URL: "https://acme.io/pricing", Title: "Pricing", Markdown: "Pricing plan: $49 per month, free trial included."},
				"https://acme.io/about":     {URL: "https://acme.io/about", Title: "About", Markdown: "Acme is headquartered in San Francisco, United States."},
				"https://acme.io/customers": {URL: "https://acme.io/customers", Title: "Customers", Markdown: "Case study: trusted by fast-growing software teams."},
				"https://acme.io/careers":   {URL: "https://acme.io/careers", Title: "Careers", Markdown: "Open positions — join our team."},
			}},
			Searcher: &fakeSearcher{results: map[string][]msearch.Result{
				`"Acme" funding`: {{Title: "Acme raises $10M", URL: "https://techcrunch.com/acme", Snippet: "Acme raised $10M Series A to expand."}},
			}},
			ResultsPerQuery: 3,
		},
		Analyzers: analyze.DefaultAnalyzers(),
		Compiler:  icprules.NewCompiler(mock),
		Arbiter:   arbiter,
		Memory:    memory.Load(dir),
	}
}

// ─── the funnel test ─────────────────────────────────────────────────────────

func TestFullFunnel(t *testing.T) {
	dir := t.TempDir()
	arbiter := &fakeArbiter{}
	p := fixturePipeline(t, dir, arbiter)
	engine := p.Engine(slog.Default())

	dossiers := fixtureDossiers()
	result, err := engine.Run(context.Background(), research.Inputs{
		DiscoveryGraph: fixtureGraph(dossiers),
		Plan:           fixturePlan(),
		Dossiers:       dossiers,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	byID := make(map[string]research.ResearchReport)
	for _, r := range result.Reports {
		byID[r.CompanyID] = r
	}

	t.Run("perfect fit is approved", func(t *testing.T) {
		r := byID["acme"]
		if r.Verdict.Verdict != research.VerdictApproved {
			t.Fatalf("acme = %s (decided_by=%s, reasons=%v), want APPROVED", r.Verdict.Verdict, r.Verdict.DecidedBy, r.Verdict.Reasons)
		}
		if r.Verdict.Confidence == 0 {
			t.Error("approved verdict must carry non-zero confidence")
		}
		if r.ExecutiveSummary == "" || len(r.Evidence) < 5 {
			t.Errorf("report must carry summary and evidence, got %d records", len(r.Evidence))
		}
	})

	t.Run("agency is rejected by static gates without any network or LLM", func(t *testing.T) {
		r := byID["adshop"]
		if r.Verdict.Verdict != research.VerdictRejected || r.Verdict.DecidedBy != "static_business_model" {
			t.Fatalf("adshop = %s / %s, want REJECTED / static_business_model", r.Verdict.Verdict, r.Verdict.DecidedBy)
		}
	})

	t.Run("dead website is rejected by the probe", func(t *testing.T) {
		r := byID["deadco"]
		if r.Verdict.Verdict != research.VerdictRejected || r.Verdict.DecidedBy != "liveness_probe" {
			t.Fatalf("deadco = %s / %s, want REJECTED / liveness_probe", r.Verdict.Verdict, r.Verdict.DecidedBy)
		}
	})

	t.Run("thin evidence is insufficient, not approved", func(t *testing.T) {
		r := byID["thinco"]
		if r.Verdict.Verdict != research.VerdictInsufficient || r.Verdict.DecidedBy != "coverage" {
			t.Fatalf("thinco = %s / %s, want INSUFFICIENT_EVIDENCE / coverage", r.Verdict.Verdict, r.Verdict.DecidedBy)
		}
		if len(r.OpenQuestions) == 0 {
			t.Error("insufficient verdicts must surface open questions")
		}
	})

	t.Run("only the survivor consumed an LLM committee call", func(t *testing.T) {
		if arbiter.calls != 1 {
			t.Errorf("committee calls = %d, want exactly 1 (acme)", arbiter.calls)
		}
	})

	t.Run("reflection ran for the thin company", func(t *testing.T) {
		if result.Metrics.ReflectionRounds == 0 {
			t.Error("the coverage gap must trigger a reflection round before rejection")
		}
	})

	t.Run("graph carries the evidence-first overlay", func(t *testing.T) {
		if n := len(result.Graph.GetNodesByType(graph.NodeTypeResearchVerdict)); n != 4 {
			t.Errorf("verdict nodes = %d, want 4", n)
		}
		if n := len(result.Graph.GetNodesByType(graph.NodeTypeResearchReport)); n != 4 {
			t.Errorf("report nodes = %d, want 4", n)
		}
		if n := len(result.Graph.GetNodesByType(graph.NodeTypeEvidence)); n == 0 {
			t.Error("evidence nodes must be persisted in the graph")
		}
	})

	// ── Run 2: everything fresh must come from memory ───────────────────────
	p2 := fixturePipeline(t, dir, &fakeArbiter{})
	engine2 := p2.Engine(slog.Default())
	dossiers2 := fixtureDossiers()
	result2, err := engine2.Run(context.Background(), research.Inputs{
		DiscoveryGraph: fixtureGraph(dossiers2),
		Plan:           fixturePlan(),
		Dossiers:       dossiers2,
	})
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if result2.Metrics.MemoryHits != 4 || result2.Metrics.Researched != 0 {
		t.Errorf("run 2: memory_hits=%d researched=%d, want 4/0 — research memory must prevent repeat work",
			result2.Metrics.MemoryHits, result2.Metrics.Researched)
	}
	if !result2.Metrics.RuleSetFromCache {
		t.Error("run 2 must reuse the cached RuleSet (no second compile call)")
	}
}
