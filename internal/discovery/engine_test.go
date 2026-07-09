package discovery

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

func TestNormalizer(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://linkedin.com/company/openai", "https://www.linkedin.com/company/openai"},
		{"https://linkedin.com/company/openai/", "https://www.linkedin.com/company/openai"},
		{"https://www.linkedin.com/company/openai?trk=miniCompany", "https://www.linkedin.com/company/openai"},
		{"https://linkedin.com/company/openai/about/", "https://www.linkedin.com/company/openai"},
		{"https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192?trk=xyz", "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192"},
	}

	for _, tc := range tests {
		got := normalizer.NormalizeURL(tc.input)
		if got != tc.expected {
			t.Errorf("NormalizeURL(%q) = %q; expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestMerge(t *testing.T) {
	c1 := merge.CandidateCompany{
		Name:          "Clerk",
		LinkedInURL:   "https://www.linkedin.com/company/clerk",
		WebsiteDomain: "clerk.com",
		Location:      "Unknown",
		EmployeeCount: "51-200",
		DiscoverySources: []string{"LinkedIn Company Search"},
		Evidences:      nil,
	}

	c2 := merge.CandidateCompany{
		Name:          "Clerk Inc.",
		LinkedInURL:   "https://www.linkedin.com/company/clerk",
		WebsiteDomain: "clerk.com",
		Location:      "San Francisco, CA",
		EmployeeCount: "Unknown",
		DiscoverySources: []string{"LinkedIn Post Search"},
		Posts: []parser.PostEntity{
			{URL: "https://www.linkedin.com/posts/clerk-dev_figma-migration", Publisher: "Marcus", PostText: "migrating Canva to Figma"},
		},
	}

	merged := merge.Merge([]merge.CandidateCompany{c1, c2})
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged company, got %d", len(merged))
	}

	m := merged[0]
	if m.Name != "Clerk Inc." {
		t.Errorf("expected Name to be Clerk Inc., got %q", m.Name)
	}
	if m.Location != "San Francisco, CA" {
		t.Errorf("expected Location SF, got %q", m.Location)
	}
	if m.EmployeeCount != "51-200" {
		t.Errorf("expected EmployeeCount 51-200, got %q", m.EmployeeCount)
	}
	if len(m.DiscoverySources) != 2 {
		t.Errorf("expected 2 discovery sources, got %d", len(m.DiscoverySources))
	}
}

func TestSignalExtractor(t *testing.T) {
	mockProv := llm.NewMockProvider()
	se := extractor.New(mockProv)

	post := parser.PostEntity{
		URL:       "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192",
		Publisher: "Clerk Design Team",
		Timestamp: time.Now(),
		PostText:  "We are migrating our templates from Canva to Figma and hiring designers.",
	}

	signals, err := se.ExtractFromPost(context.Background(), post)
	if err != nil {
		t.Fatalf("extractor failed: %v", err)
	}

	hasFigma := false
	hasCanva := false
	for _, tech := range signals.Technologies {
		if tech == "Figma" {
			hasFigma = true
		}
		if tech == "Canva" {
			hasCanva = true
		}
	}
	if !hasFigma || !hasCanva {
		t.Errorf("expected tech to contain Figma and Canva, got %v", signals.Technologies)
	}

	if len(signals.Hiring) == 0 {
		t.Error("expected hiring triggers to be parsed")
	}
}

func TestParsers(t *testing.T) {
	pageCompany := types.RawPage{
		URL:  "https://www.linkedin.com/company/clerk",
		HTML: "<!-- MOCK COMPANY PAGE FOR https://www.linkedin.com/company/clerk -->",
		Type: string(types.PageKindCompany),
	}

	comp, err := parser.ParseCompany(pageCompany)
	if err != nil {
		t.Fatalf("ParseCompany failed: %v", err)
	}
	if comp.Name != "Clerk" {
		t.Errorf("expected company name Clerk, got %q", comp.Name)
	}

	pagePost := types.RawPage{
		URL:  "https://www.linkedin.com/posts/clerk-dev_figma-migration",
		HTML: "<!-- MOCK POST PAGE FOR https://www.linkedin.com/posts/clerk-dev_figma-migration -->",
		Type: string(types.PageKindPost),
	}

	post := parser.ParsePost(pagePost)
	if post.Company != "Clerk" {
		t.Errorf("expected post company Clerk, got %q", post.Company)
	}
}

func TestEngine_Run(t *testing.T) {
	t.Setenv("MOCK_LINKEDIN", "true")

	mockProv := llm.NewMockProvider()

	// 1. Mock Planner strategy response
	mockProv.Responses["You are a Senior B2B Go-to-Market (GTM) SDR Lead, Sales Architect"] = `{
		"vendor_summary": "Vendor Zep product providing AI memory for fast retention.",
		"business_understanding": {
			"sells": "Vendor Zep product",
			"problems": "AI memory",
			"why_buy": "Fast retention",
			"outcomes": "Happy customers",
			"model": "B2B SaaS",
			"maturity": "Early-stage",
			"target_scale": "SMB",
			"industries": "AI",
			"departments": "Engineering"
		},
		"customer_understanding": {
			"primary_icp": "AI startups",
			"secondary_icp": "Scaleups",
			"icp_expansion": "Enterprise",
			"company_sizes": "10-100",
			"funding_stages": "Seed-Series A",
			"revenues": "N/A",
			"employee_sizes": "10-100",
			"geographies": "US",
			"decision_makers": "CTO",
			"champions": "Developer",
			"end_users": "Developer",
			"buying_committee": "CTO, CEO"
		},
		"discovery_dimensions": {
			"industries": ["AI"],
			"technologies": ["Zep"],
			"competitors": ["LangChain"],
			"alternative_products": ["Mem0"],
			"integrations": ["LlamaIndex"],
			"job_titles": ["AI Engineer"],
			"pain_points": ["Memory leak"]
		},
		"discovery_hypotheses": [
			{
				"statement": "If companies use Mem0, they need Zep",
				"why_matters": "High-intent migration",
				"expected_buying_signal": "Replacing Mem0",
				"confidence": 90,
				"search_dimensions": ["alternative_products"],
				"recommended_categories": ["Competitor Alternative"]
			}
		],
		"company_query_groups": [
			{
				"category": "AI Company",
				"queries": [
					{
						"query": "Zep startup",
						"priority": "High",
						"expected_company_count": 5,
						"category": "AI Company",
						"reason": "Targeting users of Zep",
						"confidence": 90
					}
				]
			}
		],
		"post_query_groups": [
			{
				"category": "Mem0 Migration",
				"queries": [
					{
						"query": "replacing Mem0",
						"priority": "High",
						"expected_post_count": 5,
						"category": "Mem0 Migration",
						"reason": "High intent migration signal",
						"confidence": 95
					}
				]
			}
		],
		"search_budget": {
			"company_queries": 2,
			"post_queries": 2,
			"max_pages_per_query": 1,
			"expected_high_conf_companies": 5,
			"expected_med_conf_companies": 5,
			"expected_low_conf_companies": 5,
			"expected_relevant_posts": 5,
			"estimated_discovery_coverage": 80
		},
		"reasoning": "Zep sells AI memory, so targeting competitor alternatives is optimal."
	}`

	// 2. Mock Query Expansion response
	mockProv.Responses["You are a Senior B2B GTM SDR Lead and Query Expansion Engine"] = `{
		"company_queries": [
			{
				"query": "Zep startup",
				"parent_query": "Zep startup",
				"expansion_type": "original",
				"reason": "Original query",
				"planner_category": "AI Company",
				"priority": "High",
				"confidence": 90
			},
			{
				"query": "Zep AI memory",
				"parent_query": "Zep startup",
				"expansion_type": "Technology",
				"reason": "Expand on Zep technology",
				"planner_category": "AI Company",
				"priority": "Medium",
				"confidence": 85
			}
		],
		"post_queries": [
			{
				"query": "replacing Mem0",
				"parent_query": "replacing Mem0",
				"expansion_type": "original",
				"reason": "Original query",
				"planner_category": "Mem0 Migration",
				"priority": "High",
				"confidence": 95
			},
			{
				"query": "switching from Mem0",
				"parent_query": "replacing Mem0",
				"expansion_type": "Migration",
				"reason": "Intent of switching from competitor",
				"planner_category": "Mem0 Migration",
				"priority": "High",
				"confidence": 88
			}
		]
	}`

	// 3. Mock Extractor response
	mockProv.Responses["You are an expert GTM SDR Lead and Data Extraction Specialist"] = `{"buying_signals":["Replacing Mem0"],"pain_points":["Memory leak"],"technologies":["Zep","Mem0"],"hiring":["AI Engineer"],"growth":[],"competitors":["LangChain","Mem0"],"use_cases":["AI Chatbot memory"]}`

	// 4. Mock Qualification response
	mockProv.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{"decision":"HOT_LEAD","confidence":95,"buying_signals":["Replacing Mem0"],"negative_signals":[],"reasoning":"High matching vendor fit.","needs_human_review":false}`

	// Instantiate Chrome browser headless using an isolated temp directory for testing
	b, err := browser.NewChromedpBrowser(true, t.TempDir())
	if err != nil {
		t.Fatalf("failed to launch browser: %v", err)
	}
	defer b.Close()

	cfg := DefaultConfig(mockProv)
	cfg.MaxCompanies = 2
	cfg.Search.MaxPages = 1
	cfg.AdaptiveDiscoveryEnabled = false

	engine := NewEngine(cfg, b, nil, false)
	defer engine.Close()

	marketGraph := graph.NewKnowledgeGraph("https://www.getzep.com/")

	plan := &planner.LeadSearchPlan{
		SearchQueries: []planner.SearchQuery{
			{Query: "Zep startup", Source: planner.SourceLinkedInCompany, Priority: planner.PriorityHigh, Category: "AI Company"},
			{Query: "Zep AI memory", Source: planner.SourceLinkedInCompany, Priority: planner.PriorityMedium, Category: "AI Company"},
			{Query: "replacing Mem0", Source: planner.SourceLinkedInPosts, Priority: planner.PriorityHigh, Category: "Mem0 Migration"},
			{Query: "switching from Mem0", Source: planner.SourceLinkedInPosts, Priority: planner.PriorityHigh, Category: "Mem0 Migration"},
		},
		SearchSources: []planner.SearchSource{planner.SourceLinkedInCompany, planner.SourceLinkedInPosts},
	}

	result, err := engine.Run(context.Background(), plan, marketGraph)
	if err != nil {
		t.Fatalf("Engine Run failed: %v", err)
	}

	if result.Metrics == nil {
		t.Fatal("expected non-nil metrics")
	}

	if result.Metrics.PlannerQueries != 4 {
		t.Errorf("expected 4 planner queries, got %d", result.Metrics.PlannerQueries)
	}
	if result.Metrics.ExpandedQueries != 4 {
		t.Errorf("expected 4 expanded queries, got %d", result.Metrics.ExpandedQueries)
	}

	// Regression guard for the streaming-collection fix: the concurrent
	// collectors must actually receive URLs and produce collected pages.
	// Before the fix, the page callback marked every URL seen, so the final
	// push saw only duplicates and the concurrent collectors were starved.
	if result.Metrics.CompaniesCollected == 0 {
		t.Error("expected concurrent collection to collect at least one company page (collector starvation regression)")
	}
	candidateNodes := 0
	if result.Graph != nil {
		candidateNodes = len(result.Graph.GetNodesByType(graph.NodeTypeCandidateCompany))
	}
	if candidateNodes == 0 {
		t.Error("expected at least one candidate_company node in the discovery graph")
	}
}

func TestEngine_AdaptiveRun(t *testing.T) {
	t.Skip("Adaptive discovery iterations removed in architecture simplification")
	t.Setenv("MOCK_LINKEDIN", "true")

	mockProv := llm.NewMockProvider()

	// 1. Mock Planner strategy response
	mockProv.Responses["You are a Senior B2B Go-to-Market (GTM) SDR Lead, Sales Architect"] = `{
		"vendor_summary": "Vendor Zep product providing AI memory for fast retention.",
		"business_understanding": {
			"sells": "Vendor Zep product",
			"problems": "AI memory",
			"why_buy": "Fast retention",
			"outcomes": "Happy customers",
			"model": "B2B SaaS",
			"maturity": "Early-stage",
			"target_scale": "SMB",
			"industries": "AI",
			"departments": "Engineering"
		},
		"customer_understanding": {
			"primary_icp": "AI startups",
			"secondary_icp": "Scaleups",
			"icp_expansion": "Enterprise",
			"company_sizes": "10-100",
			"funding_stages": "Seed-Series A",
			"revenues": "N/A",
			"employee_sizes": "10-100",
			"geographies": "US",
			"decision_makers": "CTO",
			"champions": "Developer",
			"end_users": "Developer",
			"buying_committee": "CTO, CEO"
		},
		"discovery_dimensions": {
			"industries": ["AI"],
			"technologies": ["Zep"],
			"competitors": ["LangChain"],
			"alternative_products": ["Mem0"],
			"integrations": ["LlamaIndex"],
			"job_titles": ["AI Engineer"],
			"pain_points": ["Memory leak"]
		},
		"discovery_hypotheses": [
			{
				"statement": "If companies use Mem0, they need Zep",
				"why_matters": "High-intent migration",
				"expected_buying_signal": "Replacing Mem0",
				"confidence": 90,
				"search_dimensions": ["alternative_products"],
				"recommended_categories": ["Competitor Alternative"]
			}
		],
		"company_query_groups": [
			{
				"category": "AI Company",
				"queries": [
					{
						"query": "Zep startup",
						"priority": "High",
						"expected_company_count": 5,
						"category": "AI Company",
						"reason": "Targeting users of Zep",
						"confidence": 90
					}
				]
			}
		],
		"post_query_groups": [
			{
				"category": "Mem0 Migration",
				"queries": [
					{
						"query": "replacing Mem0",
						"priority": "High",
						"expected_post_count": 5,
						"category": "Mem0 Migration",
						"reason": "High intent migration signal",
						"confidence": 95
					}
				]
			}
		],
		"search_budget": {
			"company_queries": 2,
			"post_queries": 2,
			"max_pages_per_query": 1,
			"expected_high_conf_companies": 5,
			"expected_med_conf_companies": 5,
			"expected_low_conf_companies": 5,
			"expected_relevant_posts": 5,
			"estimated_discovery_coverage": 80
		},
		"reasoning": "Zep sells AI memory, so targeting competitor alternatives is optimal."
	}`

	// 2. Mock Query Expansion response
	mockProv.Responses["You are a Senior B2B GTM SDR Lead and Query Expansion Engine"] = `{
		"company_queries": [
			{
				"query": "Zep startup",
				"parent_query": "Zep startup",
				"expansion_type": "original",
				"reason": "Original query",
				"planner_category": "AI Company",
				"priority": "High",
				"confidence": 90
			},
			{
				"query": "Zep AI memory",
				"parent_query": "Zep startup",
				"expansion_type": "Technology",
				"reason": "Expand on Zep technology",
				"planner_category": "AI Company",
				"priority": "Medium",
				"confidence": 85
			}
		],
		"post_queries": [
			{
				"query": "replacing Mem0",
				"parent_query": "replacing Mem0",
				"expansion_type": "original",
				"reason": "Original query",
				"planner_category": "Mem0 Migration",
				"priority": "High",
				"confidence": 95
			},
			{
				"query": "switching from Mem0",
				"parent_query": "replacing Mem0",
				"expansion_type": "Migration",
				"reason": "Intent of switching from competitor",
				"planner_category": "Mem0 Migration",
				"priority": "High",
				"confidence": 88
			}
		]
	}`

	// 3. Mock Adaptive Planner response
	mockProv.Responses["You are a Senior B2B Go-to-Market (GTM) SDR Lead and Adaptive Discovery Engine"] = `{
		"company_query_groups": [
			{
				"category": "Competitor Alternative",
				"queries": [
					{
						"query": "Zep alternative",
						"priority": "High",
						"expected_company_count": 5,
						"category": "Competitor Alternative",
						"reason": "Targeting alternative queries",
						"confidence": 92
					}
				]
			}
		],
		"post_query_groups": [],
		"reasoning": "Generating competitor alternative queries to cover missing signals."
	}`

	// 4. Mock Extractor response
	mockProv.Responses["You are an expert GTM SDR Lead and Data Extraction Specialist"] = `{"buying_signals":["Replacing Mem0"],"pain_points":["Memory leak"],"technologies":["Zep","Mem0"],"hiring":["AI Engineer"],"growth":[],"competitors":["LangChain","Mem0"],"use_cases":["AI Chatbot memory"]}`

	// 5. Mock Qualification response
	mockProv.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{"decision":"HOT_LEAD","confidence":95,"buying_signals":["Replacing Mem0"],"negative_signals":[],"reasoning":"High matching vendor fit.","needs_human_review":false}`

	b, err := browser.NewChromedpBrowser(true, t.TempDir())
	if err != nil {
		t.Fatalf("failed to launch browser: %v", err)
	}
	defer b.Close()

	cfg := DefaultConfig(mockProv)
	cfg.MaxCompanies = 2
	cfg.Search.MaxPages = 1
	cfg.AdaptiveDiscoveryEnabled = true
	cfg.MaxAdaptiveIterations = 1
	cfg.MinimumNewCompanies = 1 // Ensure it continues for the 1 iteration

	// Better Search Coverage configuration
	cfg.MaximumPages = 20
	cfg.MaximumPagesPerQuery = 3
	cfg.MinimumPagesPerQuery = 1

	engine := NewEngine(cfg, b, nil, false)
	defer engine.Close()

	marketGraph := graph.NewKnowledgeGraph("https://www.getzep.com/")
	plan := &planner.LeadSearchPlan{
		SearchQueries: []planner.SearchQuery{
			{Query: "Zep startup", Source: planner.SourceLinkedInCompany, Priority: planner.PriorityHigh, Category: "AI Company"},
		},
		SearchSources: []planner.SearchSource{planner.SourceLinkedInCompany},
	}

	result, err := engine.Run(context.Background(), plan, marketGraph)
	if err != nil {
		t.Fatalf("Engine Adaptive Run failed: %v", err)
	}

	if result.Metrics == nil {
		t.Fatal("expected non-nil metrics")
	}

	if result.Metrics.DiscoveryIterations != 1 {
		t.Errorf("expected 1 adaptive discovery iteration, got %d", result.Metrics.DiscoveryIterations)
	}

	if result.Metrics.AdaptiveQueriesGenerated == 0 {
		t.Error("expected adaptive queries to be generated")
	}
}

func TestEngine_IncrementalRun(t *testing.T) {
	t.Skip("Incremental discovery removed in complete rebuild")
	t.Setenv("MOCK_LINKEDIN", "true")

	// Clean up previous runs
	os.RemoveAll(".discovery")
	defer os.RemoveAll(".discovery")

	mockProv := llm.NewMockProvider()

	// Mock responses
	mockProv.Responses["You are a Senior B2B Go-to-Market (GTM) SDR Lead, Sales Architect"] = `{
		"vendor_summary": "Vendor Zep product providing AI memory for fast retention.",
		"business_understanding": {
			"sells": "Vendor Zep product",
			"problems": "AI memory",
			"why_buy": "Fast retention",
			"outcomes": "Happy customers",
			"model": "B2B SaaS",
			"maturity": "Early-stage",
			"target_scale": "SMB",
			"industries": "AI",
			"departments": "Engineering"
		},
		"customer_understanding": {
			"primary_icp": "AI startups",
			"secondary_icp": "Scaleups",
			"icp_expansion": "Enterprise",
			"company_sizes": "10-100",
			"funding_stages": "Seed-Series A",
			"revenues": "N/A",
			"employee_sizes": "10-100",
			"geographies": "US",
			"decision_makers": "CTO",
			"champions": "Developer",
			"end_users": "Developer",
			"buying_committee": "CTO, CEO"
		},
		"discovery_dimensions": {
			"industries": ["AI"],
			"technologies": ["Zep"],
			"competitors": ["LangChain"],
			"alternative_products": ["Mem0"],
			"integrations": ["LlamaIndex"],
			"job_titles": ["AI Engineer"],
			"geographies": ["US"]
		},
		"queries": [
			{
				"query": "Zep startup",
				"priority": "High",
				"expected_company_count": 5,
				"category": "Company Scale",
				"reason": "Direct lookup of company"
			}
		],
		"post_queries": [
			{
				"query": "replacing Mem0",
				"priority": "High",
				"expected_post_count": 5,
				"category": "Competitor Migration",
				"reason": "Identify users migrating"
			}
		],
		"vendor_summary": "Vendor Zep product fast retention early-stage B2B SaaS SMB AI Engineering"
	}`

	mockProv.Responses["You are a Senior B2B GTM SDR Lead and Query Expansion Engine"] = `{
		"company_queries": [
			{
				"query": "Zep startup",
				"parent_query": "Zep startup",
				"expansion_type": "original",
				"reason": "Direct lookup of company",
				"planner_category": "Company Scale",
				"priority": "High",
				"confidence": 95
			},
			{
				"query": "Zep AI memory",
				"parent_query": "Zep startup",
				"expansion_type": "Technology",
				"reason": "Expand technology details",
				"planner_category": "Company Scale",
				"priority": "High",
				"confidence": 90
			}
		],
		"post_queries": [
			{
				"query": "replacing Mem0",
				"parent_query": "replacing Mem0",
				"expansion_type": "original",
				"reason": "Identify users migrating",
				"planner_category": "Competitor Migration",
				"priority": "High",
				"confidence": 95
			},
			{
				"query": "switching from Mem0",
				"parent_query": "replacing Mem0",
				"expansion_type": "Migration",
				"reason": "Alternative search wording",
				"planner_category": "Competitor Migration",
				"priority": "Medium",
				"confidence": 85
			}
		]
	}`

	mockProv.Responses["You are an expert GTM SDR Lead and Data Extraction Specialist"] = `{"buying_signals":["Replacing Mem0"],"pain_points":["Memory leak"],"technologies":["Zep","Mem0"],"hiring":["AI Engineer"],"growth":[],"competitors":["LangChain","Mem0"],"use_cases":["AI Chatbot memory"]}`
	mockProv.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{"decision":"HOT_LEAD","confidence":95,"buying_signals":["Replacing Mem0"],"negative_signals":[],"reasoning":"High matching vendor fit.","needs_human_review":false}`

	b, err := browser.NewChromedpBrowser(true, t.TempDir())
	if err != nil {
		t.Fatalf("failed to launch browser: %v", err)
	}
	defer b.Close()

	cfg := DefaultConfig(mockProv)
	cfg.MaxCompanies = 2
	cfg.Search.MaxPages = 1
	cfg.IncrementalDiscoveryEnabled = true

	plan := &planner.LeadSearchPlan{
		SearchQueries: []planner.SearchQuery{
			{Query: "Zep startup", Source: planner.SourceLinkedInCompany, Priority: planner.PriorityHigh, Category: "AI Company"},
			{Query: "replacing Mem0", Source: planner.SourceLinkedInPosts, Priority: planner.PriorityHigh, Category: "Mem0 Migration"},
		},
		SearchSources: []planner.SearchSource{planner.SourceLinkedInCompany, planner.SourceLinkedInPosts},
	}

	// First Run (clean slate)
	engine1 := NewEngine(cfg, b, nil, false)
	defer engine1.Close()
	marketGraph1 := graph.NewKnowledgeGraph("https://www.getzep.com/")

	result1, err := engine1.Run(context.Background(), plan, marketGraph1)
	if err != nil {
		t.Fatalf("Engine Run 1 failed: %v", err)
	}

	if result1.Metrics.NewCompanies == 0 {
		t.Errorf("Expected positive new companies on run 1, got 0")
	}
	if result1.Metrics.UnchangedCompanies != 0 {
		t.Errorf("Expected 0 unchanged companies on run 1, got %d", result1.Metrics.UnchangedCompanies)
	}

	// Second Run (incremental)
	engine2 := NewEngine(cfg, b, nil, false)
	defer engine2.Close()
	marketGraph2 := graph.NewKnowledgeGraph("https://www.getzep.com/")

	result2, err := engine2.Run(context.Background(), plan, marketGraph2)
	if err != nil {
		t.Fatalf("Engine Run 2 failed: %v", err)
	}

	if result2.Metrics.NewCompanies != 0 {
		t.Errorf("Expected 0 new companies on run 2, got %d", result2.Metrics.NewCompanies)
	}
	if result2.Metrics.UnchangedCompanies == 0 {
		t.Errorf("Expected positive unchanged companies on run 2, got 0")
	}
}

func TestParseAndMerge(t *testing.T) {
	// Setup MOCK environment
	t.Setenv("MOCK_LINKEDIN", "true")
	cfg := DefaultConfig(nil)
	b, err := browser.NewChromedpBrowser(true, t.TempDir())
	if err != nil {
		t.Fatalf("failed to create browser: %v", err)
	}
	defer b.Close()
	e := NewEngine(cfg, b, nil, false)
	defer e.Close()
	ctx := context.Background()

	t.Run("Company search page -> CandidateCompany", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/company/clerk",
				HTML: "<!-- MOCK COMPANY PAGE FOR https://www.linkedin.com/company/clerk -->",
				Type: string(types.PageKindCompany),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate, got %d", len(merged))
		}
		c := merged[0]
		if c.Name != "Clerk" || c.LinkedInURL != "https://www.linkedin.com/company/clerk" {
			t.Errorf("unexpected company info: %+v", c)
		}
	})

	t.Run("Post with company URL -> Resolved to company page", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/test-post-1",
				HTML: `We migrating templates from Canva to Figma. Check out <a href="https://www.linkedin.com/company/clerk">Clerk</a>.`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate resolved from post, got %d", len(merged))
		}
		c := merged[0]
		if c.Name != "Clerk" {
			t.Errorf("expected Clerk, got %q", c.Name)
		}
		if len(c.PostEvidences) != 1 {
			t.Fatalf("expected 1 PostEvidence, got %d", len(c.PostEvidences))
		}
		pe := c.PostEvidences[0]
		if pe.ResolutionMethod != types.ResolvedByCompanyURL || pe.Confidence != 100 {
			t.Errorf("expected ResolvedByCompanyURL (100), got %s (%d)", pe.ResolutionMethod, pe.Confidence)
		}
	})

	t.Run("Post with author URN -> resolved with author_company", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/test-post-2",
				HTML: `{"actorNavigationUrl":"https://www.linkedin.com/company/clerk"}`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate, got %d", len(merged))
		}
		c := merged[0]
		if c.Name != "Clerk" {
			t.Errorf("expected Clerk, got %q", c.Name)
		}
		if len(c.PostEvidences) != 1 {
			t.Fatalf("expected 1 PostEvidence, got %d", len(c.PostEvidences))
		}
		pe := c.PostEvidences[0]
		if pe.ResolutionMethod != types.ResolvedByAuthorCompany || pe.Confidence != 100 {
			t.Errorf("expected ResolvedByAuthorCompany (100), got %s (%d)", pe.ResolutionMethod, pe.Confidence)
		}
	})

	t.Run("Post with org URN -> resolved with org_urn", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/test-post-3",
				HTML: `urn:li:fsd_company:111111`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate, got %d", len(merged))
		}
		pe := merged[0].PostEvidences[0]
		if pe.ResolutionMethod != types.ResolvedByOrgURN || pe.Confidence != 95 {
			t.Errorf("expected ResolvedByOrgURN (95), got %s (%d)", pe.ResolutionMethod, pe.Confidence)
		}
	})

	t.Run("Post with tagged mention -> resolved with tagged_company", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/test-post-4",
				HTML: `We worked with <a href="/company/clerk">@Clerk</a> on this.`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate, got %d", len(merged))
		}
		pe := merged[0].PostEvidences[0]
		if pe.ResolutionMethod != types.ResolvedByCompanyURL || pe.Confidence != 100 {
			t.Errorf("expected ResolvedByCompanyURL (100), got %s (%d)", pe.ResolutionMethod, pe.Confidence)
		}
	})

	t.Run("Post with plain text mention only -> resolve via search fallback", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/test-post-5",
				HTML: `<meta name="description" content="We worked with Clerk Inc on this.">`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate resolved from mention search, got %d", len(merged))
		}
		pe := merged[0].PostEvidences[0]
		if pe.ResolutionMethod != types.ResolvedByCompanyMention || pe.Confidence != 70 {
			t.Errorf("expected ResolvedByCompanyMention (70), got %s (%d)", pe.ResolutionMethod, pe.Confidence)
		}
	})

	t.Run("Post without company signals -> rejected/discarded", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/boring-post",
				HTML: `Just a post discussing general weather.`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 0 {
			t.Errorf("expected 0 candidates, got %d", len(merged))
		}
	})

	t.Run("Non-company types -> rejected/discarded", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/in/someperson",
				HTML: `Some person profile`,
				Type: string(types.PageKindPerson),
			},
			{
				URL:  "https://www.linkedin.com/events/someevent",
				HTML: `Some event page`,
				Type: string(types.PageKindEvent),
			},
			{
				URL:  "https://www.linkedin.com/newsletters/somenewsletter",
				HTML: `Some newsletter page`,
				Type: string(types.PageKindNewsletter),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 0 {
			t.Errorf("expected 0 candidates, got %d", len(merged))
		}
	})

	t.Run("Duplicate posts reference same company -> merged correctly with multiple evidence", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/posts/clerk-post-1",
				HTML: `migrating to Canva to Figma <a href="/company/clerk">Clerk</a>`,
				Type: string(types.PageKindPost),
			},
			{
				URL:  "https://www.linkedin.com/posts/clerk-post-2",
				HTML: `hiring first product designer at <a href="/company/clerk">Clerk</a>`,
				Type: string(types.PageKindPost),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 company candidate, got %d", len(merged))
		}
		c := merged[0]
		if len(c.PostEvidences) != 2 {
			t.Errorf("expected 2 PostEvidence entries, got %d", len(c.PostEvidences))
		}
	})

	t.Run("Showcase page -> accepted as company-like", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/showcase/clerk-enterprise",
				HTML: "<!-- MOCK COMPANY PAGE FOR https://www.linkedin.com/company/clerk -->",
				Type: string(types.PageKindShowcase),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate, got %d", len(merged))
		}
	})

	t.Run("School page -> accepted as company-like", func(t *testing.T) {
		pages := []types.RawPage{
			{
				URL:  "https://www.linkedin.com/school/mit",
				HTML: "<!-- MOCK COMPANY PAGE FOR https://www.linkedin.com/company/clerk -->",
				Type: string(types.PageKindSchool),
			},
		}
		merged := e.parseAndMerge(ctx, pages)
		if len(merged) != 1 {
			t.Fatalf("expected 1 candidate, got %d", len(merged))
		}
	})
}

