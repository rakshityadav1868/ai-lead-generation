// Package pipeline is the streaming GTM orchestrator. It consumes the
// DiscoveryBatch stream produced by the Discovery engine and coordinates the
// downstream stages — enrichment, qualification, contact discovery and
// persistence — emitting qualified leads the instant they are ready.
//
// Pipeline is an orchestrator ONLY. Every stage's business logic stays in its
// owning engine:
//
//   - enrichment    → internal/discovery/enrichment.EnrichmentEngine.Enrich
//   - qualification → internal/discovery/qualification.LeadQualificationEngine.EvaluateCompany
//   - contacts      → internal/contacts.Engine.Run + contacts.ApplyToGraph
//   - persistence   → internal/discovery.PersistCandidate
//
// The orchestrator never re-implements any of that; it only decides the order,
// wires the data between engines, and calls the caller's EmitFunc. Because it
// runs concurrently with the Discovery producer, leads for early batches surface
// while Discovery is still crawling later ones.
package pipeline

import (
	"log/slog"

	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// QualifiedLead is the unit the pipeline hands to the caller once a discovered
// company has been enriched, had its decision-makers discovered + enriched, and
// been scored by AI Qualification.
type QualifiedLead struct {
	Company       merge.CandidateCompany
	Qualification *qualification.QualificationResult
	Contacts      []contacts.Contact
	PlannerQuery  string
	BuyingSignals []string

	// People stage + AI Qualification outputs.
	People          []people.Person
	CompanyScore    int
	PeopleScore     int
	OverallScore    int
	BestContact     *people.PersonView
	OutreachContext string

	// Explanation is the structured AI-qualification reasoning (§5). Always set.
	Explanation *qualification.LeadExplanation
}

// EmitFunc receives each qualified lead the moment it is ready. The caller (a
// UI, an API, a file writer, …) decides what to do with it — the pipeline stays
// unopinionated about the sink.
type EmitFunc func(QualifiedLead)

// Config wires the orchestrator to the engines it coordinates and the business
// context qualification needs. The engines are injected so the pipeline owns no
// business logic and tests can substitute mocks.
type Config struct {
	// Downstream engines. Any of these may be nil, in which case its stage is
	// skipped (useful for tests and partial runs).
	Enrichment    Enricher
	People        PeopleDiscoverer
	Qualification Qualifier
	Contacts      ContactDiscoverer

	// Business context for qualification. These are NOT in the LeadSearchPlan;
	// they come from the BusinessProfile / PlannerStrategy the planner used.
	BusinessDescription string
	ICP                 ltypes.CustomerUnderstanding

	// ModelName is stamped onto contact graph overlays.
	ModelName string

	// OutputGraph is the graph companies + contacts are persisted into. A fresh
	// graph is created when nil.
	OutputGraph *graph.KnowledgeGraph

	Logger *slog.Logger
}
