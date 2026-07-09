package pipeline

import (
	"context"
	"log/slog"

	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// Enricher is the enrichment stage the pipeline calls. Satisfied by
// *enrichment.EnrichmentEngine.
type Enricher interface {
	Enrich(ctx context.Context, c *merge.CandidateCompany, g *graph.KnowledgeGraph) error
}

// Qualifier is the qualification stage the pipeline calls. Satisfied by
// *qualification.LeadQualificationEngine.
type Qualifier interface {
	EvaluateCompany(ctx context.Context, input qualification.QualificationInput) (*qualification.QualificationResult, error)
}

// ContactDiscoverer is the contact-discovery stage the pipeline calls. Satisfied
// by *contacts.Engine.
type ContactDiscoverer interface {
	Run(ctx context.Context, inputs []contacts.CompanyInput) (*contacts.Result, error)
}

// Pipeline coordinates the downstream stages over a DiscoveryBatch stream.
type Pipeline struct {
	cfg    Config
	logger *slog.Logger
	graph  *graph.KnowledgeGraph
}

// New builds a Pipeline. A fresh output graph is created when Config.OutputGraph
// is nil.
func New(cfg Config) *Pipeline {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	g := cfg.OutputGraph
	if g == nil {
		g = graph.NewKnowledgeGraph("")
	}
	return &Pipeline{cfg: cfg, logger: logger, graph: g}
}

// Graph returns the shared output graph the pipeline persists into.
func (p *Pipeline) Graph() *graph.KnowledgeGraph { return p.graph }

// Consume drains the DiscoveryBatch stream until it closes (or ctx is
// cancelled), processing each batch through the downstream stages and invoking
// emit for every qualified lead. It returns the accumulated output graph.
//
// Consume is meant to run concurrently with discovery.Engine.Stream: while it
// processes batch N, Discovery keeps crawling batch N+1.
func (p *Pipeline) Consume(ctx context.Context, batchCh <-chan discovery.DiscoveryBatch, emit EmitFunc) (*graph.KnowledgeGraph, error) {
	for {
		select {
		case <-ctx.Done():
			return p.graph, ctx.Err()
		case batch, ok := <-batchCh:
			if !ok {
				return p.graph, nil
			}
			p.processBatch(ctx, batch, emit)
		}
	}
}

// qualifiedLead is a company that has passed enrichment + qualification and is
// awaiting contact discovery before it is emitted.
type qualifiedLead struct {
	company merge.CandidateCompany
	result  *qualification.QualificationResult
	query   string
	signals []string
}

// processBatch runs one DiscoveryBatch through enrich → qualify → (contacts for
// qualified only) → persist → emit. Contacts are gathered once per batch for the
// qualified subset so a rejected company never costs contact-discovery budget.
func (p *Pipeline) processBatch(ctx context.Context, batch discovery.DiscoveryBatch, emit EmitFunc) {
	var pending []qualifiedLead
	var contactInputs []contacts.CompanyInput

	for _, cand := range batch.Candidates {
		if ctx.Err() != nil {
			return
		}
		company := cand.Company

		// 1. Enrichment (mutates the company profile in place).
		p.enrich(ctx, &company)

		// 2. Qualification.
		result := p.qualify(ctx, company, cand)
		// A NEEDS_ENRICHMENT verdict means "get more data, then re-judge" — give
		// it exactly one more enrichment pass before deciding.
		if result != nil && result.Decision == qualification.NeedsEnrichment && p.cfg.Enrichment != nil {
			p.enrich(ctx, &company)
			result = p.qualify(ctx, company, cand)
		}
		if result == nil || !result.ShouldResearch() {
			continue // REJECT / LOW_PRIORITY / still NEEDS_ENRICHMENT → dropped
		}

		// 3. Persist the qualified company (business logic owned by discovery).
		discovery.PersistCandidate(p.graph, &company)

		pending = append(pending, qualifiedLead{
			company: company,
			result:  result,
			query:   cand.PlannerQuery,
			signals: signalLabels(cand.BuyingSignals),
		})
		contactInputs = append(contactInputs, contacts.CompanyInput{
			CompanyID:   company.LinkedInURL, // matches PersistCandidate's node key
			CompanyName: company.Name,
			Website:     company.Website,
			LinkedInURL: company.LinkedInURL,
		})
	}

	// 4. Contact discovery for the qualified subset only, then persist overlays.
	contactsByCompany := p.discoverContacts(ctx, contactInputs)

	// 5. Emit each qualified lead immediately.
	if emit == nil {
		return
	}
	for _, pl := range pending {
		emit(QualifiedLead{
			Company:       pl.company,
			Qualification: pl.result,
			Contacts:      contactsByCompany[pl.company.LinkedInURL],
			PlannerQuery:  pl.query,
			BuyingSignals: pl.signals,
		})
	}
}

// enrich runs the enrichment engine if configured; failures are logged and
// swallowed so one bad company never stalls the stream.
func (p *Pipeline) enrich(ctx context.Context, company *merge.CandidateCompany) {
	if p.cfg.Enrichment == nil {
		return
	}
	if err := p.cfg.Enrichment.Enrich(ctx, company, p.graph); err != nil {
		p.logger.Warn("pipeline: enrichment failed", "company", company.Name, "error", err)
	}
}

// qualify builds the QualificationInput from the company + its discovery
// provenance and runs the qualification engine.
func (p *Pipeline) qualify(ctx context.Context, company merge.CandidateCompany, cand discovery.DiscoveryCandidate) *qualification.QualificationResult {
	if p.cfg.Qualification == nil {
		return nil
	}
	input := qualification.QualificationInput{
		BusinessDescription: p.cfg.BusinessDescription,
		ICP:                 p.cfg.ICP,
		Company: qualification.CompanySummary{
			Name:        company.Name,
			LinkedInURL: company.LinkedInURL,
			Website:     company.Website,
			About:       company.About,
			Description: company.Description,
			Industry:    company.Industry,
			Employees:   company.EmployeeCount,
			Location:    firstNonEmpty(company.Location, company.Headquarters),
			Specialties: company.Specialities,
		},
		Evidence: buildEvidence(cand.Evidence),
	}
	result, err := p.cfg.Qualification.EvaluateCompany(ctx, input)
	if err != nil {
		p.logger.Warn("pipeline: qualification failed", "company", company.Name, "error", err)
		return nil
	}
	return result
}

// discoverContacts runs the contacts engine for the qualified companies and
// overlays the verified contacts onto the graph. It returns the contacts keyed
// by CompanyID (the LinkedIn URL) so emit can attach them per lead.
func (p *Pipeline) discoverContacts(ctx context.Context, inputs []contacts.CompanyInput) map[string][]contacts.Contact {
	out := make(map[string][]contacts.Contact)
	if p.cfg.Contacts == nil || len(inputs) == 0 {
		return out
	}
	result, err := p.cfg.Contacts.Run(ctx, inputs)
	if err != nil || result == nil {
		if err != nil {
			p.logger.Warn("pipeline: contact discovery failed", "companies", len(inputs), "error", err)
		}
		return out
	}
	contacts.ApplyToGraph(p.graph, result, p.cfg.ModelName)
	for _, cc := range result.Companies {
		out[cc.CompanyID] = cc.Contacts
	}
	return out
}

// buildEvidence maps discovery post evidence into the qualification evidence
// shape.
func buildEvidence(pe []types.PostEvidence) []qualification.Evidence {
	if len(pe) == 0 {
		return nil
	}
	out := make([]qualification.Evidence, 0, len(pe))
	for _, e := range pe {
		out = append(out, qualification.Evidence{
			PageURL:    e.URL,
			PageType:   "post",
			Snippet:    e.Text,
			Confidence: e.Confidence,
		})
	}
	return out
}

// signalLabels flattens weighted buying signals to their human-readable labels.
func signalLabels(sigs []planner.WeightedSignal) []string {
	if len(sigs) == 0 {
		return nil
	}
	out := make([]string, 0, len(sigs))
	for _, s := range sigs {
		out = append(out, s.Label)
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
