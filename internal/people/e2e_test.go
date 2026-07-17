package people

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// richTeamPage is a fixture team page carrying names, titles, a published email,
// a LinkedIn URL and buying/tech/hiring/expansion signal text.
func richTeamPage() string {
	return strings.Join([]string{
		"# Our Team",
		"Jane Founder - Co-Founder & CEO",
		"Email: jane@acme.com",
		"https://www.linkedin.com/in/janefounder",
		"We build payment infrastructure on Go and Kubernetes.",
		"We're hiring engineers as we expand into new markets.",
		"John Smith, CTO",
	}, "\n")
}

// TestEndToEnd_PeopleEngine_GraphCacheIncremental exercises the real People
// Engine.Run (discovery + deterministic enrichment + cache) end-to-end against a
// fake fetcher, overlays the result onto a knowledge graph, and re-runs to prove
// the incremental cache. It asserts the full spec checklist for this stage.
func TestEndToEnd_PeopleEngine_GraphCacheIncremental(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	md := richTeamPage()
	newFetcher := func() *fakeFetcher {
		return &fakeFetcher{pages: map[string]*gather.FetchedPage{
			"acme.com":      {URL: "https://acme.com", Markdown: md},
			"acme.com/team": {URL: "https://acme.com/team", Markdown: md},
		}}
	}
	dir := t.TempDir()
	inputs := []CompanyInput{{
		CompanyID: "https://linkedin.com/company/acme", CompanyName: "Acme", Website: "https://acme.com",
	}}

	buildEngine := func(force bool) *Engine {
		ff := newFetcher()
		cfg := DefaultConfig()
		cfg.StateDir = dir
		cfg.Workers = 1
		cfg.Force = force
		cfg.Fetcher = ff
		cfg.Sources = DefaultSources(ff, nil, 6)
		eng, err := NewEngine(cfg, logger)
		if err != nil {
			t.Fatalf("NewEngine: %v", err)
		}
		return eng
	}

	// ── Run 1: fresh discovery ───────────────────────────────────────────────
	res, err := buildEngine(false).Run(ctx, inputs)
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if len(res.Companies) != 1 {
		t.Fatalf("expected 1 company, got %d", len(res.Companies))
	}
	cp := res.Companies[0]
	if len(cp.People) != 2 {
		t.Fatalf("expected 2 decision makers (Jane, John), got %d: %+v", len(cp.People), cp.People)
	}

	var jane *Person
	for i := range cp.People {
		// ✓ every person has evidence, ✓ confidence is explainable
		if len(cp.People[i].Evidence) == 0 {
			t.Errorf("%s has no evidence", cp.People[i].Name)
		}
		if cp.People[i].ConfidenceBreakdown == nil || len(cp.People[i].ConfidenceBreakdown.Reasons) == 0 {
			t.Errorf("%s has no explainable confidence", cp.People[i].Name)
		}
		if cp.People[i].Name == "Jane Founder" {
			jane = &cp.People[i]
		}
	}
	if jane == nil {
		t.Fatal("expected Jane Founder discovered")
	}
	// ✓ contacts normalized: Jane has a verified email + a linkedin, agreement across sources
	var hasVerifiedEmail, hasLinkedIn bool
	for _, c := range jane.Contacts {
		if c.Type == ContactEmail && c.Status == ContactVerified && c.Value == "jane@acme.com" {
			hasVerifiedEmail = true
		}
		if c.Type == ContactLinkedIn {
			hasLinkedIn = true
		}
	}
	if !hasVerifiedEmail {
		t.Errorf("expected Jane's verified email, got %+v", jane.Contacts)
	}
	if !hasLinkedIn {
		t.Errorf("expected Jane's linkedin contact, got %+v", jane.Contacts)
	}
	if len(jane.Signals) == 0 {
		t.Errorf("expected Jane to carry signals (payments/tech/hiring/expansion), got none")
	}

	// ── Graph overlay ────────────────────────────────────────────────────────
	g := graph.NewKnowledgeGraph("https://acme.com")
	candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, inputs[0].CompanyID)
	g.AddNode(&graph.Node{ID: candidateID, Type: graph.NodeTypeCandidateCompany, Value: "Acme", CanonicalName: "Acme", Confidence: 80})
	stats := ApplyToGraphStats(g, res, "test-model")
	if stats.Persons < 2 || stats.Roles == 0 || stats.Evidence == 0 {
		t.Fatalf("graph overlay incomplete: %+v", stats)
	}
	// ✓ every company has people nodes with graph relationships
	rels := map[graph.RelationType]int{}
	for _, r := range g.Relationships {
		rels[r.Type]++
	}
	for _, want := range []graph.RelationType{graph.RelTypeHasContact, graph.RelTypeWorksAt, graph.RelTypeHasRole, graph.RelTypeHasEvidence} {
		if rels[want] == 0 {
			t.Errorf("missing %s relationships", want)
		}
	}
	// ✓ graph remains valid (no invalid types / dangling endpoints)
	for _, e := range g.Validate() {
		if e.Severity == "error" && (strings.Contains(e.Message, "invalid") || strings.Contains(e.Message, "missing")) {
			t.Errorf("graph invalid: %+v", e)
		}
	}

	// ── Run 2: incremental cache hit (same inputs, fresh) ────────────────────
	res2, err := buildEngine(false).Run(ctx, inputs)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if res2.Metrics.MemoryHits != 1 {
		t.Errorf("expected a memory hit on unchanged re-run, got %d", res2.Metrics.MemoryHits)
	}
	if !res2.Companies[0].FromMemory {
		t.Errorf("expected company served from memory on re-run")
	}

	// ── Run 3: forced re-discovery merges incrementally, no duplicates ───────
	res3, err := buildEngine(true).Run(ctx, inputs)
	if err != nil {
		t.Fatalf("Run 3: %v", err)
	}
	// ✓ no duplicate people, stable IDs preserved across the incremental merge
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, p := range res3.Companies[0].People {
		if names[p.Name] {
			t.Errorf("duplicate person after incremental merge: %s", p.Name)
		}
		names[p.Name] = true
		ids[p.ID] = true
	}
	if len(res3.Companies[0].People) != 2 {
		t.Errorf("expected still 2 people after incremental re-run, got %d", len(res3.Companies[0].People))
	}
	if !ids[jane.ID] {
		t.Errorf("Jane's stable ID %q not preserved across incremental merge", jane.ID)
	}
}
