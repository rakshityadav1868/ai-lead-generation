// Package market provides the Market Inferrer (Step 7 of the Business
// Understanding Engine pipeline). It infers target market attributes — primary
// industries, company sizes, departments, technical maturity, buying motion,
// product category, and market position — from the completed Business Knowledge
// Graph using a hybrid deterministic scan + single LLM synthesis call.
//
// The output is written directly back into the Knowledge Graph so that
// downstream engines (e.g., the Market Understanding Engine) can read it
// without repeating the inference.
package market

// InferredDimension is a single inferred attribute of the target market.
// Every dimension carries a confidence score, a human-readable reasoning trace,
// evidence snippets (verbatim text from the website), and the values of the
// graph nodes that supported the inference.
type InferredDimension struct {
	Value            string   `json:"value"`             // canonical name
	Confidence       int      `json:"confidence"`        // 0-100
	Reasoning        string   `json:"reasoning"`         // LLM explanation of how it was derived
	EvidenceSnippets []string `json:"evidence_snippets"` // verbatim website text
	SupportingNodes  []string `json:"supporting_nodes"`  // values of contributing graph nodes
}

// MarketInferenceResult holds all 9 inferred target market dimensions.
// A dimension with an empty Value or Confidence < 40 is considered UNKNOWN
// and will not be written to the graph.
type MarketInferenceResult struct {
	// PrimaryIndustries are the most likely industries to derive value from
	// the product, ordered by confidence descending.
	PrimaryIndustries []InferredDimension `json:"primary_industries"`

	// SecondaryIndustries are additional industries with meaningful but lower
	// confidence signals.
	SecondaryIndustries []InferredDimension `json:"secondary_industries"`

	// CompanySizes describes the ideal customer company size(s) — e.g.,
	// "Startup", "SMB", "Mid Market", "Enterprise".
	CompanySizes []InferredDimension `json:"company_sizes"`

	// Departments identifies the primary buyer/user departments — e.g.,
	// "Engineering", "AI Team", "Sales", "Marketing".
	Departments []InferredDimension `json:"departments"`

	// TechnicalMaturity describes the expected technical sophistication of
	// the target customer — "Non Technical", "Low Code", "Technical",
	// "Developer First", "API First", "AI Native".
	TechnicalMaturity InferredDimension `json:"technical_maturity"`

	// BuyingMotion describes how the product is typically purchased —
	// "Product Led Growth", "Enterprise Sales", "Self Serve", "Usage Based",
	// "Bottom Up Adoption", "Top Down Procurement".
	BuyingMotion InferredDimension `json:"buying_motion"`

	// ProductCategory is the fundamental product category the company sells —
	// "AI Infrastructure", "Developer Tools", "CRM", "Payment Infrastructure".
	ProductCategory InferredDimension `json:"product_category"`

	// MarketPosition is the company's strategic position within its market —
	// "Developer First", "Enterprise First", "API First", "AI Native",
	// "Open Source", "B2B SaaS", "Vertical SaaS", "Horizontal SaaS".
	MarketPosition InferredDimension `json:"market_position"`
}
