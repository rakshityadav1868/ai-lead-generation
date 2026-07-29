package companyclass

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// DefaultBatchSize is companies per model call.
// Keep small: large batches often truncate JSON and zero out the whole batch.
// 4 is more reliable on cheap/flash models (recent classified=2 failed=2 runs).
const DefaultBatchSize = 4

// MaxDescriptionRunes trims about-text fed to the model.
const MaxDescriptionRunes = 1200

// Classifier runs batch buyer-side company classification via an LLM provider.
type Classifier struct {
	Provider  llm.Provider
	BatchSize int
	// ModelVersion overrides the default ModelVersion constant when non-empty.
	ModelVersion string
}

// ClassifyBatch classifies one batch of companies (caller should chunk).
// On malformed JSON it retries once; on second failure returns zero-confidence
// placeholders so the pipeline never refuses (spec §11).
func (c *Classifier) ClassifyBatch(ctx context.Context, inputs []Input) ([]Classification, error) {
	if c == nil || c.Provider == nil {
		return nil, fmt.Errorf("companyclass: classifier requires an LLM provider")
	}
	if len(inputs) == 0 {
		return nil, nil
	}

	system := classificationSystemPrompt()
	user := buildUserPrompt(inputs)

	out, err := c.completeAndParse(ctx, system, user, inputs)
	if err != nil {
		// Retry up to 2× on parse/complete failure (timeouts + truncated JSON).
		var lastErr error = err
		for attempt := 0; attempt < 2; attempt++ {
			out, err = c.completeAndParse(ctx, system, user, inputs)
			if err == nil {
				lastErr = nil
				break
			}
			lastErr = err
		}
		if lastErr != nil {
			// Last resort: classify one-by-one so a single bad row doesn't zero the batch.
			if len(inputs) > 1 {
				var recovered []Classification
				for _, one := range inputs {
					single, serr := c.completeAndParse(ctx, system, buildUserPrompt([]Input{one}), []Input{one})
					if serr != nil || len(single) == 0 {
						recovered = append(recovered, zeroConfidenceOne(one, serrString(serr, lastErr)))
						continue
					}
					recovered = append(recovered, single...)
				}
				return recovered, nil
			}
			return zeroConfidencePlaceholders(inputs, lastErr.Error()), nil
		}
	}
	return out, nil
}

func serrString(err, fallback error) string {
	if err != nil {
		return err.Error()
	}
	if fallback != nil {
		return fallback.Error()
	}
	return "classification failed"
}

// ClassifyAll chunks inputs into batches and classifies each.
func (c *Classifier) ClassifyAll(ctx context.Context, inputs []Input) ([]Classification, error) {
	bs := c.BatchSize
	if bs <= 0 {
		bs = DefaultBatchSize
	}
	var all []Classification
	for i := 0; i < len(inputs); i += bs {
		end := i + bs
		if end > len(inputs) {
			end = len(inputs)
		}
		batch, err := c.ClassifyBatch(ctx, inputs[i:end])
		if err != nil {
			return all, err
		}
		all = append(all, batch...)
	}
	return all, nil
}

func (c *Classifier) completeAndParse(ctx context.Context, system, user string, inputs []Input) ([]Classification, error) {
	resp, err := c.Provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: system,
		UserPrompt:   user,
		MaxTokens:    8192,
		Temperature:  0.0,
	})
	if err != nil {
		return nil, err
	}
	if resp == nil || strings.TrimSpace(resp.Content) == "" {
		return nil, fmt.Errorf("empty model response")
	}
	raw := stripCodeFence(resp.Content)
	parsed, err := parseClassificationArray(raw)
	if err != nil {
		return nil, err
	}
	mv := c.ModelVersion
	if mv == "" {
		mv = ModelVersion
	}
	now := time.Now().UTC()
	out := make([]Classification, 0, len(inputs))
	byID := make(map[string]Classification, len(parsed))
	for _, p := range parsed {
		p = Sanitize(p)
		p.ModelVersion = mv
		p.ClassifiedAt = now
		if p.CompanyID != "" {
			byID[p.CompanyID] = p
		}
	}
	// Preserve input order; fill missing ids with low-confidence estimates.
	for _, in := range inputs {
		if cl, ok := byID[in.CompanyID]; ok {
			out = append(out, applyThinInput(in, cl))
			continue
		}
		// Position-based fallback if model omitted company_id but returned enough rows.
		out = append(out, zeroConfidenceOne(in, "model omitted company_id"))
	}
	// If model returned same count without ids matching, try index align.
	if allMissingIDs(out) && len(parsed) == len(inputs) {
		out = out[:0]
		for i, in := range inputs {
			cl := Sanitize(parsed[i])
			cl.CompanyID = in.CompanyID
			cl.ModelVersion = mv
			cl.ClassifiedAt = now
			out = append(out, applyThinInput(in, cl))
		}
	}
	return out, nil
}

// applyThinInput enforces Spec §11: empty/thin About → low confidence, no domain inventing.
func applyThinInput(in Input, cl Classification) Classification {
	if !HasUsableAbout(in.Description) {
		if cl.Confidence >= 0.4 {
			cl.Confidence = 0.25
		}
		// Replace domain-guess reasons when About was empty.
		if looksLikeDomainGuess(cl.Reason) || cl.Reason == "" {
			cl.Reason = "missing company about text"
		}
	}
	// Strip domain-guess phrasing even when about was present but model slipped.
	if looksLikeDomainGuess(cl.Reason) {
		cl.Confidence = minFloat(cl.Confidence, 0.35)
		if HasUsableAbout(in.Description) {
			// Prefer structured fields; short buyer reason from industries.
			if len(cl.SellsToIndustry) > 0 && cl.SellsToType != "" {
				cl.Reason = "sells " + cl.SellsToType + " into " + cl.SellsToIndustry[0]
			} else {
				cl.Reason = "weak buyer signal from about text"
			}
		} else {
			cl.Reason = "missing company about text"
		}
	}
	// Fill product_category from About when model omitted it (common on small models).
	if cl.ProductCategory == "" || cl.ProductCategory == CatOther || cl.ProductCategoryConfidence < 0.4 {
		if cat, conf := InferProductCategoryFromAbout(in.Description, cl.Reason); cat != CatOther {
			if cl.ProductCategory == "" || cl.ProductCategory == CatOther || conf > cl.ProductCategoryConfidence {
				cl.ProductCategory = cat
				cl.ProductCategoryConfidence = conf
			}
		}
	}
	// Tighten buyer industries from About (e.g. ad targeting → agencies, not software_tech).
	cl.SellsToIndustry = InferBuyerIndustriesFromAbout(in.Description, cl.Reason, cl.SellsToIndustry)
	return cl
}

func looksLikeDomainGuess(reason string) bool {
	low := strings.ToLower(reason)
	return strings.Contains(low, "domain") ||
		strings.Contains(low, "likely b2b software") ||
		strings.Contains(low, "assume b2b") ||
		strings.Contains(low, ".ai") ||
		strings.Contains(low, "tld") ||
		strings.Contains(low, "name suggests") ||
		strings.Contains(low, "labs domain")
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// NotClassifiedPlaceholder is stored when we refuse LLM without About text.
func NotClassifiedPlaceholder(in Input) Classification {
	return Classification{
		CompanyID:       in.CompanyID,
		SellsToType:     SellsToMixed,
		SellsToIndustry: []string{"other"},
		SellsToIndustryOther: "unclassified",
		BuyerMarketSize: MarketOver100k, // permissive — never hide for missing about
		BuyerOrgSize:    OrgMixed,
		SalesMotion:     MotionUnknown,
		IsSoftware:      false,
		Confidence:      0,
		Reason:          "missing company about text",
		ModelVersion:    ModelVersion,
		ClassifiedAt:    time.Now().UTC(),
	}
}

func allMissingIDs(cs []Classification) bool {
	for _, c := range cs {
		if c.Confidence > 0 && c.SellsToType != "" && c.SellsToType != "unknown" {
			// Has real data but wrong path — not "all missing"
			if c.Reason == "model omitted company_id" || c.Confidence == 0 {
				continue
			}
			return false
		}
		if c.Reason != "model omitted company_id" && c.Confidence > 0 {
			return false
		}
	}
	// Only treat as all-missing if every row is a zero placeholder.
	for _, c := range cs {
		if c.Reason != "model omitted company_id" {
			return false
		}
	}
	return len(cs) > 0
}

func zeroConfidencePlaceholders(inputs []Input, why string) []Classification {
	out := make([]Classification, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, zeroConfidenceOne(in, why))
	}
	return out
}

func zeroConfidenceOne(in Input, why string) Classification {
	reason := "classification failed, flagged for review"
	if why != "" {
		// Keep one sentence, short.
		reason = "classification failed: review manually"
	}
	return Classification{
		CompanyID:       in.CompanyID,
		SellsToType:     SellsToMixed,
		SellsToIndustry: []string{"other"},
		BuyerMarketSize: MarketOver100k, // permissive default so we don't hide
		BuyerOrgSize:    OrgMixed,
		SalesMotion:     MotionUnknown,
		IsSoftware:      false,
		Confidence:      0,
		Reason:          reason,
		ModelVersion:    ModelVersion,
		ClassifiedAt:    time.Now().UTC(),
	}
}

func classificationSystemPrompt() string {
	industries := strings.Join(AllowedSellsToIndustry, ", ")
	categories := strings.Join(AllowedProductCategories, ", ")
	return strings.TrimSpace(`
You classify companies for lead qualification. Answer TWO separate questions
from the About text only (never guess from the company name or domain):

  1) WHO do they SELL TO? (buyer side)
  2) WHAT product category do they sell? (seller product — not "is it software?")

Return a single JSON object only (no prose, no markdown):
{"companies":[ ... one object per company, same order as input ... ]}

Schema per company object:
{
  "company_id": string,
  "sells_to_type": "b2b" | "b2c" | "b2g" | "mixed",
  "sells_to_industry": [array from the buyer vertical list],
  "sells_to_industry_other": string or null,
  "buyer_market_size": "under_1k" | "1k_to_10k" | "10k_to_100k" | "over_100k",
  "buyer_org_size": "smb" | "mid_market" | "enterprise" | "mixed",
  "sales_motion": "self_serve" | "sales_led" | "procurement_tender" | "channel_partner" | "unknown",
  "is_software": boolean,
  "builds_own_data_tooling": boolean,
  "product_category": string from product category list,
  "product_category_confidence": number between 0 and 1,
  "confidence": number between 0 and 1,
  "reason": string, max 15 words, about BUYERS and product, not the domain
}

Buyer verticals (sells_to_industry):
` + industries + `

Product categories (product_category — WHAT they sell):
` + categories + `

Guidance:
- sells_to_industry = who the CUSTOMER is (enterprise, healthcare, …).
- product_category = product family (lead_generation, sales_engagement, …).
  Algominds finding buyers for sales teams → lead_generation.
  Nooks dialer/engagement → sales_engagement.
  Onyx IQ loan software for banks → vertical_saas (not lead_generation).
  Ekreative / dev agency / consultancy → services_agency (NOT payments_billing).
  Waypoint-style AI support / helpdesk → customer_support (NOT payments_billing).
  Industry-specific SaaS (dental, lending ops) → vertical_saas.
- NEVER assign payments_billing from shared "revenue", "monetization", "CRO", or
  "Head of Revenue" language alone. Only true payments/billing PRODUCT companies.
- confidence = buyer-side confidence; product_category_confidence is SEPARATE.
  You may be sure about buyers but unsure about category.
- buyer_market_size = how many organisations worldwide could buy this.
- builds_own_data_tooling true ONLY if they run crawling/scraping/enrichment infra.
- reason: e.g. "AI agents sold to large enterprises" — NEVER "AI domain".
- If About is thin, set confidences below 0.5. Never invent from domain TLD.
`)
}

func buildUserPrompt(inputs []Input) string {
	var b strings.Builder
	b.WriteString("For each company, classify WHO THEY SELL TO from the About text.\n")
	b.WriteString("Companies:\n")
	for i, in := range inputs {
		desc := trimDescription(in.Description)
		if desc == "" {
			desc = "(empty — do not guess from name/domain; set confidence below 0.3)"
		}
		emp := in.EmployeeBand
		if emp == "" {
			emp = "unknown"
		}
		ind := strings.TrimSpace(in.Industry)
		if ind == "" {
			ind = "unknown"
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = in.CompanyID
		}
		// Domain is NOT the primary signal — omit from model prompt to reduce
		// "AI domain, likely B2B" hallucinations. Keep id + about + firmographics.
		fmt.Fprintf(&b, "%d. id: %s | name: %s | industry: %s | employees: %s | about: %s\n",
			i+1, in.CompanyID, name, ind, emp, desc)
	}
	return b.String()
}

func trimDescription(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// First paragraph only.
	if i := strings.Index(s, "\n\n"); i > 0 {
		s = s[:i]
	}
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= MaxDescriptionRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:MaxDescriptionRunes]) + "…"
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func parseClassificationArray(raw string) ([]Classification, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty model response")
	}
	// Prefer array; some models wrap in {"companies":[...]}
	var arr []Classification
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		return arr, nil
	}
	// Extract first [...] if prose leaked.
	if i := strings.Index(raw, "["); i >= 0 {
		if j := strings.LastIndex(raw, "]"); j > i {
			if err := json.Unmarshal([]byte(raw[i:j+1]), &arr); err == nil {
				return arr, nil
			}
		}
	}
	var wrap struct {
		Companies []Classification `json:"companies"`
		Results   []Classification `json:"results"`
	}
	if err := json.Unmarshal([]byte(raw), &wrap); err == nil {
		if len(wrap.Companies) > 0 {
			return wrap.Companies, nil
		}
		if len(wrap.Results) > 0 {
			return wrap.Results, nil
		}
	}
	return nil, fmt.Errorf("could not parse classification JSON")
}

// Sanitize clamps enums to the closed sets; drops free-form industries.
func Sanitize(c Classification) Classification {
	c.SellsToType = sanitizeOne(c.SellsToType, map[string]bool{
		SellsToB2B: true, SellsToB2C: true, SellsToB2G: true, SellsToMixed: true,
	}, SellsToMixed)

	c.BuyerMarketSize = sanitizeOne(c.BuyerMarketSize, map[string]bool{
		MarketUnder1k: true, Market1kTo10k: true, Market10kTo100k: true, MarketOver100k: true,
	}, MarketOver100k)

	c.BuyerOrgSize = sanitizeOne(c.BuyerOrgSize, map[string]bool{
		OrgSMB: true, OrgMidMarket: true, OrgEnterprise: true, OrgMixed: true,
	}, OrgMixed)

	c.ProductCategory = NormalizeProductCategory(c.ProductCategory)
	if c.ProductCategoryConfidence < 0 {
		c.ProductCategoryConfidence = 0
	}
	if c.ProductCategoryConfidence > 1 {
		c.ProductCategoryConfidence = 1
	}
	// If category is other/empty but conf high, clamp conf.
	if (c.ProductCategory == "" || c.ProductCategory == CatOther) && c.ProductCategoryConfidence > 0.5 {
		c.ProductCategoryConfidence = 0.4
	}

	c.SalesMotion = sanitizeOne(c.SalesMotion, map[string]bool{
		MotionSelfServe: true, MotionSalesLed: true, MotionProcurement: true,
		MotionChannelPartner: true, MotionUnknown: true,
	}, MotionUnknown)

	var inds []string
	seen := map[string]bool{}
	hasOther := false
	for _, v := range c.SellsToIndustry {
		v = strings.ToLower(strings.TrimSpace(v))
		v = normalizeIndustryAlias(v)
		if !allowedIndustrySet[v] {
			// Unknown free-form → fold into other
			if v != "" && c.SellsToIndustryOther == "" {
				c.SellsToIndustryOther = v
			}
			v = "other"
		}
		if v == "other" {
			hasOther = true
		}
		if !seen[v] {
			seen[v] = true
			inds = append(inds, v)
		}
	}
	if len(inds) == 0 {
		inds = []string{"other"}
		hasOther = true
	}
	c.SellsToIndustry = inds
	if hasOther && strings.TrimSpace(c.SellsToIndustryOther) == "" {
		c.SellsToIndustryOther = "unspecified"
	}
	if !hasOther {
		c.SellsToIndustryOther = ""
	}

	if c.Confidence < 0 {
		c.Confidence = 0
	}
	if c.Confidence > 1 {
		c.Confidence = 1
	}
	c.Reason = clampWords(c.Reason, 15)
	c.CompanyID = strings.TrimSpace(c.CompanyID)
	return c
}

func sanitizeOne(v string, allowed map[string]bool, fallback string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if allowed[v] {
		return v
	}
	return fallback
}

// normalizeIndustryAlias maps common model misspellings onto the closed enum.
func normalizeIndustryAlias(v string) string {
	switch v {
	case "health care", "healthtech", "medical", "hospitals", "health":
		return "healthcare"
	case "fintech", "banking", "financial_services", "finance":
		return "finance_banking"
	case "saas", "software", "tech", "technology", "it":
		return "software_tech"
	case "gov", "public_sector", "b2g":
		return "government"
	case "e-commerce", "ecommerce", "retail":
		return "retail_ecommerce"
	case "hr", "recruiting", "recruitment", "talent":
		return "hr_recruiting"
	case "logistics", "supply_chain":
		return "logistics_supply"
	case "realestate", "property":
		return "real_estate"
	case "media", "entertainment":
		return "media_entertainment"
	case "energy", "utilities":
		return "energy_utilities"
	case "devs", "developer":
		return "developers"
	case "agency", "services", "consulting":
		return "agencies_services"
	case "non-profit", "ngo":
		return "nonprofit"
	default:
		return v
	}
}

func clampWords(s string, max int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if s == "" {
		return ""
	}
	parts := strings.Fields(s)
	if len(parts) <= max {
		return s
	}
	return strings.Join(parts[:max], " ")
}
