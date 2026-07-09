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
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// Enricher is the enrichment stage the pipeline calls. Satisfied by
// *enrichment.EnrichmentEngine.
type Enricher interface {
	Enrich(ctx context.Context, c *merge.CandidateCompany, g *graph.KnowledgeGraph) error
}

// PeopleDiscoverer is the people discovery + enrichment stage the pipeline
// calls. Satisfied by *people.Engine. It is deterministic (no LLM) and its
// HTTP sources are immune to the LinkedIn browser cooldown.
type PeopleDiscoverer interface {
	Run(ctx context.Context, inputs []people.CompanyInput) (*people.PeopleResult, error)
}

// Qualifier is the qualification stage the pipeline calls. Satisfied by
// *qualification.LeadQualificationEngine. The pipeline gates the people stage
// behind EvaluateCompany, then blends the people dimension with ScoreLead so it
// never spends people budget on a rejected company.
type Qualifier interface {
	EvaluateCompany(ctx context.Context, input qualification.QualificationInput) (*qualification.QualificationResult, error)
	ScoreLead(ctx context.Context, companyResult *qualification.QualificationResult, input qualification.LeadInput) *qualification.LeadResult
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

// qualifiedLead is a company that has passed enrichment + qualification (and had
// its people discovered + scored) and is awaiting contact discovery before it is
// emitted.
type qualifiedLead struct {
	company merge.CandidateCompany
	lead    *qualification.LeadResult
	people  []people.Person
	query   string
	signals []string
}

// processBatch runs one DiscoveryBatch through enrich → company-qualify (gate) →
// people discovery → people scoring → (contacts for qualified only) → persist →
// emit. People discovery and people scoring run ONLY for companies that pass the
// company gate, so a rejected company never costs people/contact budget.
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

		// 2. Company qualification (the gate).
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

		// 3. People discovery + enrichment (deterministic, no LLM), gated behind
		//    the company qualification.
		discovered := p.discoverPeople(ctx, company)

		// 4. AI Qualification: blend company + people into the scored lead.
		lead := p.scoreLead(ctx, result, company, cand, discovered)

		// 5. Persist the qualified company + its people overlay.
		discovery.PersistCandidate(p.graph, &company)
		p.persistPeople(company.LinkedInURL, company.Name, company.Website, discovered)

		pending = append(pending, qualifiedLead{
			company: company,
			lead:    lead,
			people:  discovered,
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

	// 6. Contact discovery for the qualified subset only, then persist overlays.
	contactsByCompany := p.discoverContacts(ctx, contactInputs)

	// 7. Emit each qualified lead immediately.
	if emit == nil {
		return
	}
	for _, pl := range pending {
		emit(QualifiedLead{
			Company:         pl.company,
			Qualification:   pl.lead.Company,
			Contacts:        contactsByCompany[pl.company.LinkedInURL],
			PlannerQuery:    pl.query,
			BuyingSignals:   pl.signals,
			People:          pl.people,
			CompanyScore:    pl.lead.CompanyScore,
			PeopleScore:     pl.lead.PeopleScore,
			OverallScore:    pl.lead.OverallScore,
			BestContact:     pl.lead.BestContact,
			OutreachContext: pl.lead.OutreachContext,
			Explanation:     pl.lead.Explanation,
		})
	}
}

// discoverPeople runs the deterministic people stage for one qualified company.
// Failures/absent engine degrade to no people (never stalls the stream).
func (p *Pipeline) discoverPeople(ctx context.Context, company merge.CandidateCompany) []people.Person {
	if p.cfg.People == nil {
		return nil
	}
	result, err := p.cfg.People.Run(ctx, []people.CompanyInput{{
		CompanyID:   company.LinkedInURL, // matches PersistCandidate's node key
		CompanyName: company.Name,
		Website:     company.Website,
		LinkedInURL: company.LinkedInURL,
	}})
	if err != nil || result == nil {
		if err != nil {
			p.logger.Warn("pipeline: people discovery failed", "company", company.Name, "error", err)
		}
		return nil
	}
	for _, cp := range result.Companies {
		if cp.CompanyID == company.LinkedInURL {
			return cp.People
		}
	}
	return nil
}

// scoreLead blends the company qualification with the people dimension. When no
// Qualifier is configured it degrades to a company-only LeadResult so the
// pipeline still produces a lead.
func (p *Pipeline) scoreLead(ctx context.Context, companyResult *qualification.QualificationResult, company merge.CandidateCompany, cand discovery.DiscoveryCandidate, discovered []people.Person) *qualification.LeadResult {
	if p.cfg.Qualification == nil {
		return &qualification.LeadResult{
			Company:      companyResult,
			CompanyScore: companyResult.QualificationScore,
			OverallScore: companyResult.QualificationScore,
			Reasoning:    companyResult.Reasoning,
		}
	}
	views := make([]people.PersonView, 0, len(discovered))
	for _, person := range discovered {
		views = append(views, person.View())
	}
	input := qualification.LeadInput{
		BusinessDescription: p.cfg.BusinessDescription,
		ICP:                 p.cfg.ICP,
		Company:             companySummaryOf(company),
		Evidence:            buildEvidence(cand.Evidence),
		People:              views,
	}
	return p.cfg.Qualification.ScoreLead(ctx, companyResult, input)
}

// persistPeople overlays the discovered people onto the shared graph (one-company
// PeopleResult). Called after PersistCandidate so the company node exists for the
// CONTACT_FOR edges.
func (p *Pipeline) persistPeople(companyID, companyName, website string, discovered []people.Person) {
	if len(discovered) == 0 {
		return
	}
	people.ApplyToGraph(p.graph, &people.PeopleResult{
		Companies: []people.CompanyPeople{{
			CompanyID:   companyID,
			CompanyName: companyName,
			Website:     website,
			People:      discovered,
			Status:      "ok",
		}},
	}, p.cfg.ModelName)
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
		Company:             companySummaryOf(company),
		Evidence:            buildEvidence(cand.Evidence),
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

// companySummaryOf projects a discovered/enriched company into the
// qualification CompanySummary shape (shared by company qualification and lead
// scoring).
func companySummaryOf(company merge.CandidateCompany) qualification.CompanySummary {
	return qualification.CompanySummary{
		Name:        company.Name,
		LinkedInURL: company.LinkedInURL,
		Website:     company.Website,
		About:       company.About,
		Description: company.Description,
		Industry:    company.Industry,
		Employees:   company.EmployeeCount,
		Location:    firstNonEmpty(company.Location, company.Headquarters),
		Specialties: company.Specialities,
	}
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
