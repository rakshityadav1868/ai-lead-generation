package market

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// GraphSignals is a compact set of typed signals extracted deterministically
// from the Business Knowledge Graph. These signals pre-warm the LLM synthesis
// call with structured facts, reducing prompt length while improving accuracy.
type GraphSignals struct {
	// Extracted entity values
	IndustryNodes    []string // values of existing industry nodes
	DepartmentValues []string // from buyer_persona.department properties
	CompanySizeHints []string // from pricing, customer.company_size, feature names
	PricingModels    []string // "subscription", "usage_based", "freemium", "enterprise"
	ProductValues    []string
	FeatureValues    []string
	CompetitorValues []string
	CustomerValues   []string
	PersonaValues    []string
	IntegrationValues []string
	UseCaseValues    []string
	ProblemValues    []string
	BusinessModels   []string

	// Derived boolean signals
	HasEnterpriseRef bool // enterprise page, SSO, SAML, custom contracts
	HasAPIRef        bool // product described as API, SDK, REST, GraphQL
	HasFreeTierRef   bool // free trial, free tier, freemium detected
	HasSelfServeRef  bool // sign up, self-service, no-sales-call checkout
	HasDocRef        bool // documentation, API reference detected

	// Quantitative signals
	IntegrationCount int
	CompetitorCount  int
	CustomerCount    int
}

// ScanGraph performs a zero-cost deterministic scan of the knowledge graph and
// returns structured signals for use by the LLM synthesis prompt. Nodes of all
// types are inspected; properties are read for department, company_size, model,
// and enterprise indicators.
func ScanGraph(g *graph.KnowledgeGraph) GraphSignals {
	var sigs GraphSignals

	seenDepts := make(map[string]bool)

	for _, node := range g.Nodes {
		switch node.Type {
		case graph.NodeTypeIndustry:
			sigs.IndustryNodes = appendUnique(sigs.IndustryNodes, node.Value)

		case graph.NodeTypeBuyerPersona:
			if dept, ok := node.Properties["department"]; ok && dept != "" && !seenDepts[dept] {
				sigs.DepartmentValues = append(sigs.DepartmentValues, dept)
				seenDepts[dept] = true
			}
			// personas can also carry company_size hints
			if cs, ok := node.Properties["company_size"]; ok && cs != "" {
				sigs.CompanySizeHints = appendUnique(sigs.CompanySizeHints, cs)
			}
			sigs.PersonaValues = appendUnique(sigs.PersonaValues, node.Value)

		case graph.NodeTypeCustomer:
			sigs.CustomerValues = appendUnique(sigs.CustomerValues, node.Value)
			sigs.CustomerCount++
			if cs, ok := node.Properties["company_size"]; ok && cs != "" {
				sigs.CompanySizeHints = appendUnique(sigs.CompanySizeHints, cs)
			}
			if ind, ok := node.Properties["industry"]; ok && ind != "" {
				sigs.IndustryNodes = appendUnique(sigs.IndustryNodes, ind)
			}

		case graph.NodeTypePricing:
			if model, ok := node.Properties["model"]; ok && model != "" {
				sigs.PricingModels = appendUnique(sigs.PricingModels, model)
			}
			if ent, ok := node.Properties["enterprise"]; ok {
				if ent == "true" {
					sigs.HasEnterpriseRef = true
					sigs.CompanySizeHints = appendUnique(sigs.CompanySizeHints, "enterprise")
				}
			}
			if st, ok := node.Properties["starting_price"]; ok && st != "" {
				lower := strings.ToLower(st)
				if strings.Contains(lower, "free") {
					sigs.HasFreeTierRef = true
				}
			}
			// Add the full pricing value for context
			sigs.PricingModels = appendUnique(sigs.PricingModels, node.Value)

		case graph.NodeTypeBusinessModel:
			sigs.BusinessModels = appendUnique(sigs.BusinessModels, node.Value)
			if mt, ok := node.Properties["model_type"]; ok {
				sigs.BusinessModels = appendUnique(sigs.BusinessModels, mt)
			}
			if rm, ok := node.Properties["revenue_model"]; ok {
				sigs.BusinessModels = appendUnique(sigs.BusinessModels, rm)
			}
			// Detect API signals in business model
			lower := strings.ToLower(node.Value)
			if strings.Contains(lower, "api") {
				sigs.HasAPIRef = true
			}

		case graph.NodeTypeProduct:
			sigs.ProductValues = appendUnique(sigs.ProductValues, node.Value)
			// Detect API in product names
			lower := strings.ToLower(node.Value)
			if strings.Contains(lower, "api") || strings.Contains(lower, "sdk") {
				sigs.HasAPIRef = true
			}
			if desc, ok := node.Properties["description"]; ok {
				lower := strings.ToLower(desc)
				if hasAnyOf(lower, "api", "sdk", "rest", "graphql", "grpc", "endpoint") {
					sigs.HasAPIRef = true
				}
				if hasAnyOf(lower, "enterprise", "sso", "saml", "compliance") {
					sigs.HasEnterpriseRef = true
				}
			}

		case graph.NodeTypeFeature:
			sigs.FeatureValues = appendUnique(sigs.FeatureValues, node.Value)
			lower := strings.ToLower(node.Value)
			if hasAnyOf(lower, "sso", "saml", "ldap", "scim", "okta", "enterprise") {
				sigs.HasEnterpriseRef = true
				sigs.CompanySizeHints = appendUnique(sigs.CompanySizeHints, "enterprise")
			}
			if hasAnyOf(lower, "api", "sdk", "cli", "webhook", "rest") {
				sigs.HasAPIRef = true
			}
			if hasAnyOf(lower, "free trial", "free tier", "freemium") {
				sigs.HasFreeTierRef = true
			}
			if hasAnyOf(lower, "self-serve", "self serve", "sign up", "signup") {
				sigs.HasSelfServeRef = true
			}
			if hasAnyOf(lower, "documentation", "api reference", "docs") {
				sigs.HasDocRef = true
			}

		case graph.NodeTypeCompetitor:
			sigs.CompetitorValues = appendUnique(sigs.CompetitorValues, node.Value)
			sigs.CompetitorCount++

		case graph.NodeTypeIntegration:
			sigs.IntegrationValues = appendUnique(sigs.IntegrationValues, node.Value)
			sigs.IntegrationCount++

		case graph.NodeTypeUseCase:
			sigs.UseCaseValues = appendUnique(sigs.UseCaseValues, node.Value)

		case graph.NodeTypeProblem:
			sigs.ProblemValues = appendUnique(sigs.ProblemValues, node.Value)
		}

		// Scan all evidence snippets for enterprise/API/self-serve signals.
		for _, ev := range node.Evidence {
			lower := strings.ToLower(ev.Snippet)
			if hasAnyOf(lower, "enterprise", "sso", "saml", "dedicated onboarding", "custom contract") {
				sigs.HasEnterpriseRef = true
			}
			if hasAnyOf(lower, "api", "sdk", "rest", " endpoint", "webhook", "cli") {
				sigs.HasAPIRef = true
			}
			if hasAnyOf(lower, "free trial", "free tier", "freemium", "start for free") {
				sigs.HasFreeTierRef = true
			}
			if hasAnyOf(lower, "sign up", "signup", "get started", "self-serve", "no credit card") {
				sigs.HasSelfServeRef = true
			}
			if hasAnyOf(lower, "documentation", "api reference", "developer guide") {
				sigs.HasDocRef = true
			}
		}
	}

	return sigs
}

// BuildCompactSummary produces a structured text summary of the graph for
// inclusion in the LLM inference prompt. It is token-efficient — it uses
// a compact format rather than raw JSON.
func BuildCompactSummary(g *graph.KnowledgeGraph, sigs GraphSignals) string {
	var sb strings.Builder

	// Company header
	companies := g.GetNodesByType(graph.NodeTypeCompany)
	if len(companies) > 0 {
		c := companies[0]
		sb.WriteString("COMPANY: " + c.Value + "\n")
		if desc, ok := c.Properties["description"]; ok {
			sb.WriteString("DESCRIPTION: " + desc + "\n")
		}
		if tag, ok := c.Properties["tagline"]; ok {
			sb.WriteString("TAGLINE: " + tag + "\n")
		}
	}
	sb.WriteString("\n")

	// Business model
	if len(sigs.BusinessModels) > 0 {
		sb.WriteString("BUSINESS MODEL: " + strings.Join(sigs.BusinessModels, ", ") + "\n")
	}
	if len(sigs.PricingModels) > 0 {
		sb.WriteString("PRICING: " + strings.Join(sigs.PricingModels, ", ") + "\n")
	}
	boolFlags := []string{}
	if sigs.HasAPIRef {
		boolFlags = append(boolFlags, "API product")
	}
	if sigs.HasEnterpriseRef {
		boolFlags = append(boolFlags, "Enterprise tier")
	}
	if sigs.HasFreeTierRef {
		boolFlags = append(boolFlags, "Free tier")
	}
	if sigs.HasSelfServeRef {
		boolFlags = append(boolFlags, "Self-serve")
	}
	if len(boolFlags) > 0 {
		sb.WriteString("SIGNALS: " + strings.Join(boolFlags, " | ") + "\n")
	}
	sb.WriteString("\n")

	// Products
	if len(sigs.ProductValues) > 0 {
		sb.WriteString("PRODUCTS (" + itoa(len(sigs.ProductValues)) + "):\n")
		for _, p := range sigs.ProductValues {
			// Find description
			for _, node := range g.Nodes {
				if node.Type == graph.NodeTypeProduct && node.Value == p {
					if desc, ok := node.Properties["description"]; ok {
						sb.WriteString("- " + p + ": " + desc + "\n")
					} else if len(node.Evidence) > 0 {
						sb.WriteString("- " + p + ": " + truncate(node.Evidence[0].Snippet, 80) + "\n")
					} else {
						sb.WriteString("- " + p + "\n")
					}
					break
				}
			}
		}
		sb.WriteString("\n")
	}

	// Features (top 8)
	if len(sigs.FeatureValues) > 0 {
		top := sigs.FeatureValues
		if len(top) > 8 {
			top = top[:8]
		}
		sb.WriteString("FEATURES: " + strings.Join(top, ", ") + "\n\n")
	}

	// Use cases (top 6)
	if len(sigs.UseCaseValues) > 0 {
		top := sigs.UseCaseValues
		if len(top) > 6 {
			top = top[:6]
		}
		sb.WriteString("USE CASES: " + strings.Join(top, ", ") + "\n\n")
	}

	// Problems
	if len(sigs.ProblemValues) > 0 {
		top := sigs.ProblemValues
		if len(top) > 5 {
			top = top[:5]
		}
		sb.WriteString("PROBLEMS SOLVED: " + strings.Join(top, ", ") + "\n\n")
	}

	// Customers
	if len(sigs.CustomerValues) > 0 {
		sb.WriteString("CUSTOMERS (" + itoa(sigs.CustomerCount) + "):\n")
		for _, cv := range sigs.CustomerValues {
			for _, node := range g.Nodes {
				if node.Type == graph.NodeTypeCustomer && node.Value == cv {
					ind := node.Properties["industry"]
					sz := node.Properties["company_size"]
					named := node.Properties["is_named"]
					parts := []string{}
					if named == "true" {
						parts = append(parts, "named")
					}
					if sz != "" && sz != "unknown" {
						parts = append(parts, sz)
					}
					if ind != "" && ind != "unknown" {
						parts = append(parts, ind)
					}
					if len(parts) > 0 {
						sb.WriteString("- " + cv + " (" + strings.Join(parts, ", ") + ")\n")
					} else {
						sb.WriteString("- " + cv + "\n")
					}
					break
				}
			}
		}
		sb.WriteString("\n")
	}

	// Buyer Personas
	if len(sigs.PersonaValues) > 0 {
		sb.WriteString("BUYER PERSONAS (" + itoa(len(sigs.PersonaValues)) + "):\n")
		for _, pv := range sigs.PersonaValues {
			for _, node := range g.Nodes {
				if node.Type == graph.NodeTypeBuyerPersona && node.Value == pv {
					dept := node.Properties["department"]
					sen := node.Properties["seniority"]
					isBuyer := node.Properties["is_buyer"]
					role := ""
					if isBuyer == "true" {
						role = "buyer"
					} else {
						role = "user"
					}
					sb.WriteString("- " + pv + " (" + dept + ", " + sen + ", " + role + ")\n")
					break
				}
			}
		}
		sb.WriteString("\n")
	}

	// Competitors
	if len(sigs.CompetitorValues) > 0 {
		sb.WriteString("COMPETITORS: " + strings.Join(sigs.CompetitorValues, ", ") + "\n\n")
	}

	// Integrations (top 6)
	if len(sigs.IntegrationValues) > 0 {
		top := sigs.IntegrationValues
		if len(top) > 6 {
			top = top[:6]
		}
		sb.WriteString("INTEGRATIONS (" + itoa(sigs.IntegrationCount) + "): " + strings.Join(top, ", ") + "\n\n")
	}

	// Existing industry nodes
	if len(sigs.IndustryNodes) > 0 {
		sb.WriteString("EXPLICIT INDUSTRIES: " + strings.Join(sigs.IndustryNodes, ", ") + "\n")
	}

	return strings.TrimSpace(sb.String())
}

// --- helpers ---

func appendUnique(slice []string, s string) []string {
	if s == "" || s == "unknown" {
		return slice
	}
	for _, existing := range slice {
		if strings.EqualFold(existing, s) {
			return slice
		}
	}
	return append(slice, s)
}

func hasAnyOf(s string, terms ...string) bool {
	for _, t := range terms {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 10)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
