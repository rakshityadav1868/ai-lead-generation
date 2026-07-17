package business

import (
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// BusinessProfile is the single, structured output of the Business Understanding
// engine. It describes a company factually - derived from its website - and is
// the ONLY type callers receive. It never exposes graph nodes, relationships,
// the KnowledgeGraph, extraction traces, or internal pipeline metadata.
type BusinessProfile struct {
	// Identity & description.
	Name        string `json:"name"`
	Tagline     string `json:"tagline,omitempty"`
	Description string `json:"description,omitempty"`
	WebsiteURL  string `json:"website_url"`

	// What the company sells.
	Products      []Product      `json:"products,omitempty"`
	Features      []Feature      `json:"features,omitempty"`
	BusinessModel *BusinessModel `json:"business_model,omitempty"`
	Pricing       []PricingTier  `json:"pricing,omitempty"`

	// Who it sells to.
	TargetCustomers    []Customer `json:"target_customers,omitempty"`
	BuyerPersonas      []Persona  `json:"buyer_personas,omitempty"`
	TargetIndustries   []string   `json:"target_industries,omitempty"`
	TargetCompanySizes []string   `json:"target_company_sizes,omitempty"`

	// Value it delivers.
	PainPoints []string `json:"pain_points,omitempty"`
	UseCases   []string `json:"use_cases,omitempty"`
	Keywords   []string `json:"keywords,omitempty"`
}

// Evidence is a single supporting snippet traced back to a crawled page. It is a
// profile-local type so the public API never depends on graph internals.
type Evidence struct {
	URL     string `json:"url,omitempty"`
	Snippet string `json:"snippet,omitempty"`
	Heading string `json:"heading,omitempty"`
}

// Product is a product or service the company offers.
type Product struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Confidence  int        `json:"confidence"`
	Evidence    []Evidence `json:"evidence,omitempty"`
}

// Feature is a capability of the company's product(s).
type Feature struct {
	Name       string     `json:"name"`
	Confidence int        `json:"confidence"`
	Evidence   []Evidence `json:"evidence,omitempty"`
}

// BusinessModel describes how the company makes money.
type BusinessModel struct {
	Type         string     `json:"type"`
	RevenueModel string     `json:"revenue_model,omitempty"`
	Confidence   int        `json:"confidence"`
	Evidence     []Evidence `json:"evidence,omitempty"`
}

// PricingTier is a single pricing plan or model the company offers.
type PricingTier struct {
	Name          string     `json:"name"`
	Model         string     `json:"model,omitempty"`
	StartingPrice string     `json:"starting_price,omitempty"`
	Enterprise    bool       `json:"enterprise,omitempty"`
	Confidence    int        `json:"confidence"`
	Evidence      []Evidence `json:"evidence,omitempty"`
}

// Customer is a target customer segment or named customer.
type Customer struct {
	Name        string     `json:"name"`
	Industry    string     `json:"industry,omitempty"`
	CompanySize string     `json:"company_size,omitempty"`
	Named       bool       `json:"named,omitempty"`
	Confidence  int        `json:"confidence"`
	Evidence    []Evidence `json:"evidence,omitempty"`
}

// Persona is a buyer or user persona for the product.
type Persona struct {
	Title      string     `json:"title"`
	Department string     `json:"department,omitempty"`
	Seniority  string     `json:"seniority,omitempty"`
	IsBuyer    bool       `json:"is_buyer,omitempty"`
	Confidence int        `json:"confidence"`
	Evidence   []Evidence `json:"evidence,omitempty"`
}

// maxEvidencePerItem caps how many supporting snippets are attached to any
// single profile item to keep the output compact.
const maxEvidencePerItem = 3

// maxKeywords caps the number of derived keywords.
const maxKeywords = 25

// buildProfile projects the resolved entities into the public
// BusinessProfile. Nodes below minConfidence are excluded
// (the company anchor node is always kept so the profile is never nameless).
func buildProfile(resolvedEntities []extractor.Entity, minConfidence int, websiteURL string) *BusinessProfile {
	p := &BusinessProfile{
		WebsiteURL: websiteURL,
	}

	keep := func(e extractor.Entity) bool { return e.Confidence >= minConfidence }

	// Identity - anchor node, always included if present.
	var companyEntity *extractor.Entity
	for _, e := range resolvedEntities {
		if e.Type == graph.NodeTypeCompany {
			if companyEntity == nil || e.Confidence > companyEntity.Confidence {
				cpy := e
				companyEntity = &cpy
			}
		}
	}
	if companyEntity != nil {
		p.Name = companyEntity.Value
		p.Tagline = companyEntity.Properties["tagline"]
		p.Description = companyEntity.Properties["description"]
	}

	// Products.
	for _, e := range resolvedEntities {
		if e.Type != graph.NodeTypeProduct || !keep(e) {
			continue
		}
		p.Products = append(p.Products, Product{
			Name:        e.Value,
			Description: e.Properties["description"],
			Confidence:  e.Confidence,
			Evidence:    toEvidence(e.Evidence),
		})
	}

	// Features.
	for _, e := range resolvedEntities {
		if e.Type != graph.NodeTypeFeature || !keep(e) {
			continue
		}
		p.Features = append(p.Features, Feature{
			Name:       e.Value,
			Confidence: e.Confidence,
			Evidence:   toEvidence(e.Evidence),
		})
	}

	// Business model - first qualifying node.
	for _, e := range resolvedEntities {
		if e.Type == graph.NodeTypeBusinessModel && keep(e) {
			p.BusinessModel = &BusinessModel{
				Type:         firstNonEmpty(e.Properties["model_type"], e.Value),
				RevenueModel: e.Properties["revenue_model"],
				Confidence:   e.Confidence,
				Evidence:     toEvidence(e.Evidence),
			}
			break
		}
	}

	// Pricing.
	companySizes := newStringSet()
	for _, e := range resolvedEntities {
		if e.Type != graph.NodeTypePricing || !keep(e) {
			continue
		}
		enterprise := e.Properties["enterprise"] == "true"
		p.Pricing = append(p.Pricing, PricingTier{
			Name:          e.Value,
			Model:         e.Properties["model"],
			StartingPrice: e.Properties["starting_price"],
			Enterprise:    enterprise,
			Confidence:    e.Confidence,
			Evidence:      toEvidence(e.Evidence),
		})
		if enterprise {
			companySizes.add("Enterprise")
		}
	}

	// Target customers (+ derive industries and company sizes).
	industries := newStringSet()
	for _, e := range resolvedEntities {
		if e.Type != graph.NodeTypeCustomer || !keep(e) {
			continue
		}
		industry := e.Properties["industry"]
		size := e.Properties["company_size"]
		p.TargetCustomers = append(p.TargetCustomers, Customer{
			Name:        e.Value,
			Industry:    industry,
			CompanySize: size,
			Named:       e.Properties["is_named"] == "true",
			Confidence:  e.Confidence,
			Evidence:    toEvidence(e.Evidence),
		})
		industries.add(industry)
		companySizes.add(size)
	}

	// Explicit industry nodes reinforce the target-industry list.
	for _, e := range resolvedEntities {
		if e.Type == graph.NodeTypeIndustry && keep(e) {
			industries.add(e.Value)
		}
	}
	p.TargetIndustries = industries.sorted()
	p.TargetCompanySizes = companySizes.sorted()

	// Buyer personas.
	for _, e := range resolvedEntities {
		if e.Type != graph.NodeTypeBuyerPersona || !keep(e) {
			continue
		}
		p.BuyerPersonas = append(p.BuyerPersonas, Persona{
			Title:      e.Value,
			Department: e.Properties["department"],
			Seniority:  e.Properties["seniority"],
			IsBuyer:    e.Properties["is_buyer"] == "true",
			Confidence: e.Confidence,
			Evidence:   toEvidence(e.Evidence),
		})
	}

	// Pain points (problems solved).
	pains := newStringSet()
	for _, e := range resolvedEntities {
		if e.Type == graph.NodeTypeProblem && keep(e) {
			pains.add(e.Value)
		}
	}
	p.PainPoints = pains.sorted()

	// Use cases.
	useCases := newStringSet()
	for _, e := range resolvedEntities {
		if e.Type == graph.NodeTypeUseCase && keep(e) {
			useCases.add(e.Value)
		}
	}
	p.UseCases = useCases.sorted()

	// Keywords - a compact, deduplicated set of salient terms describing the
	// business, derived from the factual entities already extracted.
	p.Keywords = deriveKeywords(p)

	return p
}

// deriveKeywords builds a deduplicated keyword set from the most salient factual
// attributes of the profile (products, features, industries, use cases).
func deriveKeywords(p *BusinessProfile) []string {
	kw := newStringSet()
	for _, pr := range p.Products {
		kw.add(pr.Name)
	}
	for _, f := range p.Features {
		kw.add(f.Name)
	}
	for _, ind := range p.TargetIndustries {
		kw.add(ind)
	}
	for _, uc := range p.UseCases {
		kw.add(uc)
	}
	out := kw.sorted()
	if len(out) > maxKeywords {
		out = out[:maxKeywords]
	}
	return out
}

// toEvidence converts internal graph evidence into profile-local evidence,
// dropping empty snippets and capping the count.
func toEvidence(in []graph.Evidence) []Evidence {
	if len(in) == 0 {
		return nil
	}
	out := make([]Evidence, 0, len(in))
	for _, e := range in {
		if e.Snippet == "" && e.PageURL == "" {
			continue
		}
		out = append(out, Evidence{
			URL:     e.PageURL,
			Snippet: e.Snippet,
			Heading: e.NearestHeading,
		})
		if len(out) >= maxEvidencePerItem {
			break
		}
	}
	if len(out) == 0 {
		return nil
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

// stringSet collects unique, non-empty, case-insensitively deduplicated strings
// while preserving the first-seen casing.
type stringSet struct {
	seen  map[string]bool
	items []string
}

func newStringSet() *stringSet {
	return &stringSet{seen: make(map[string]bool)}
}

func (s *stringSet) add(v string) {
	v = strings.TrimSpace(v)
	if v == "" || strings.EqualFold(v, "unknown") {
		return
	}
	key := strings.ToLower(v)
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	s.items = append(s.items, v)
}

func (s *stringSet) sorted() []string {
	if len(s.items) == 0 {
		return nil
	}
	out := make([]string, len(s.items))
	copy(out, s.items)
	sort.Strings(out)
	return out
}
