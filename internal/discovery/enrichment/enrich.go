package enrichment

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const enrichmentSystemPrompt = `You are a B2B Data Enrichment Engine.
Your job is to read a company's LinkedIn profile and crawled website pages, and extract structured metadata and buying signals.

Do NOT score, qualify, or judge the company. Do NOT decide if they are good or bad. ONLY extract fact-based intelligence.

Provide your output as a single, valid JSON object matching this schema:
{
  "description": {
    "value": "Description of the company",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "business_model": {
    "value": "B2B SaaS | B2C SaaS | Agency | Marketplace | e-Commerce | etc.",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "industry": {
    "value": "Industry of the company",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "employee_size": {
    "value": "Approx employee size or range",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "headquarters": {
    "value": "City, Country",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "geography": {
    "value": "Region or country constraint",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "technologies": {
    "value": ["list", "of", "detected", "technologies", "e.g. Shopify, Stripe, Klaviyo"],
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "products": {
    "value": ["list", "of", "products", "sold"],
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "services": {
    "value": ["list", "of", "services", "offered"],
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "customer_segments": {
    "value": ["SMB", "Enterprise", "Mid-Market", "etc."],
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "integrations": {
    "value": ["list", "of", "integrations", "mentioned"],
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "pricing_availability": {
    "value": "Public pricing exists | Request quote | Self-serve available | etc.",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "careers": {
    "value": "Careers page exists | Link to greenhouse/lever | etc.",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "funding_mentions": {
    "value": "Series A raised | VC funded | Bootstrapped | etc.",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "hiring_mentions": {
    "value": "Hiring sales | Hiring engineers | No active hiring found | etc.",
    "confidence": 0-100,
    "source_url": "URL where found"
  },
  "buying_signals": [
    {
      "signal_type": "Hiring | Expansion | New Product | Funding | AI Adoption | Partnerships | Enterprise Launches | etc.",
      "statement": "Detailed sentence summarizing the event or signal",
      "confidence": 0-100,
      "source_url": "URL where found"
    }
  ]
}

Only return raw JSON. Do NOT wrap output in markdown code blocks.`

// pageTimeout is the maximum time allowed per individual page fetch.
// Slow websites must never block the whole enrichment pipeline.
const pageTimeout = 10 * time.Second

// crawlPriority defines the order of additional pages to crawl after homepage,
// and which URL patterns to look for. We stop as soon as we have enough info.
var crawlPriority = []string{"about", "product", "features", "pricing", "careers", "jobs", "contact"}

// sufficiencyFields are the fields we check to decide if we have enough
// information from the homepage alone and can skip additional page crawls.
func hasSufficientInfo(c *merge.CandidateCompany) bool {
	filled := 0
	if strings.TrimSpace(c.Description) != "" || strings.TrimSpace(c.About) != "" {
		filled++
	}
	if strings.TrimSpace(c.Industry) != "" {
		filled++
	}
	if len(c.Products) > 0 || len(c.Services) > 0 {
		filled++
	}
	if len(c.Technologies) > 0 {
		filled++
	}
	if strings.TrimSpace(c.BusinessModel) != "" {
		filled++
	}
	// 3 or more important fields filled = sufficient for enrichment
	return filled >= 3
}

type ExtractedField struct {
	Value      interface{} `json:"value"`
	Confidence int         `json:"confidence"`
	SourceURL  string      `json:"source_url"`
}

// UnmarshalJSON tolerates shape drift from the LLM. The prompt asks for a
// {value, confidence, source_url} envelope, but models sometimes emit the bare
// value instead — e.g. "technologies": [] or "industry": "SaaS". Without this,
// one stray field aborts the whole enrichment unmarshal, wasting the LLM call
// and forcing the company through with no enriched data. Here a non-object token
// is simply kept as Value so the rest of the result survives.
func (f *ExtractedField) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if trimmed[0] == '{' {
		// Normal envelope. Alias drops the custom method to avoid recursion.
		type alias ExtractedField
		var a alias
		if err := json.Unmarshal(data, &a); err != nil {
			return err
		}
		*f = ExtractedField(a)
		return nil
	}
	// Array or scalar — keep the raw value, no confidence/source available.
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	f.Value = v
	return nil
}

type ExtractedBuyingSignal struct {
	SignalType string `json:"signal_type"`
	Statement  string `json:"statement"`
	Confidence int    `json:"confidence"`
	SourceURL  string `json:"source_url"`
}

type EnrichmentResult struct {
	Description         ExtractedField          `json:"description"`
	BusinessModel       ExtractedField          `json:"business_model"`
	Industry            ExtractedField          `json:"industry"`
	EmployeeSize        ExtractedField          `json:"employee_size"`
	Headquarters        ExtractedField          `json:"headquarters"`
	Geography           ExtractedField          `json:"geography"`
	Technologies        ExtractedField          `json:"technologies"`
	Products            ExtractedField          `json:"products"`
	Services            ExtractedField          `json:"services"`
	CustomerSegments    ExtractedField          `json:"customer_segments"`
	Integrations        ExtractedField          `json:"integrations"`
	PricingAvailability ExtractedField          `json:"pricing_availability"`
	Careers             ExtractedField          `json:"careers"`
	FundingMentions     ExtractedField          `json:"funding_mentions"`
	HiringMentions      ExtractedField          `json:"hiring_mentions"`
	BuyingSignals       []ExtractedBuyingSignal `json:"buying_signals"`
}

type EnrichmentEngine struct {
	provider llm.Provider
	prober   Prober
	fetcher  Fetcher
}

func NewEnrichmentEngine(provider llm.Provider, timeout time.Duration) *EnrichmentEngine {
	f, _ := NewHTTPFetcher(pageTimeout)
	return &EnrichmentEngine{
		provider: provider,
		prober:   NewHTTPProber(pageTimeout),
		fetcher:  f,
	}
}

// NormalizeProfile ensures Name, LinkedIn URL, Website, etc. are canonical.
func NormalizeProfile(c *merge.CandidateCompany) {
	c.Name = strings.TrimSpace(c.Name)
	c.LinkedInURL = strings.TrimSpace(c.LinkedInURL)
	c.Website = strings.TrimSpace(c.Website)
	if c.Website != "" {
		if !strings.HasPrefix(c.Website, "http://") && !strings.HasPrefix(c.Website, "https://") {
			c.Website = "https://" + c.Website
		}
		u, err := url.Parse(c.Website)
		if err == nil {
			c.WebsiteDomain = strings.ToLower(u.Host)
			c.WebsiteDomain = strings.TrimPrefix(c.WebsiteDomain, "www.")
		}
	}
	c.Industry = strings.TrimSpace(c.Industry)
	c.EmployeeCount = strings.TrimSpace(c.EmployeeCount)
	c.Headquarters = strings.TrimSpace(c.Headquarters)
	c.Description = strings.TrimSpace(c.Description)
	c.CompanyType = strings.TrimSpace(c.CompanyType)
	c.Location = strings.TrimSpace(c.Location)
}

// fetchWithTimeout wraps a page fetch with a hard per-page deadline.
// If the fetch times out or fails, it returns nil without propagating the error,
// so the caller can continue enriching with whatever pages it already has.
func (e *EnrichmentEngine) fetchWithTimeout(ctx context.Context, pageURL string) *FetchedPage {
	pageCtx, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()
	page, err := e.fetcher.Fetch(pageCtx, pageURL)
	if err != nil {
		return nil
	}
	return page
}

// Enrich runs website crawl, liveness probe, and LLM extraction on a company candidate.
//
// Crawl strategy (Homepage First):
//  1. Probe liveness.
//  2. Fetch homepage.
//  3. Check if important fields are already available from LinkedIn + homepage.
//  4. Only crawl additional pages (about, product, pricing, careers, contact)
//     if important information is still missing — stopping as soon as enough is found.
//
// Each page fetch is capped at pageTimeout (10 s). A slow or failing page is
// skipped and enrichment continues with the pages already collected.
func (e *EnrichmentEngine) Enrich(ctx context.Context, c *merge.CandidateCompany, g *graph.KnowledgeGraph) error {
	NormalizeProfile(c)

	c.Liveness = string(LivenessUnknown)
	var crawledPages []*FetchedPage

	if c.Website != "" {
		// Step 1: Probe liveness with timeout.
		probeCtx, cancel := context.WithTimeout(ctx, pageTimeout)
		probe := e.prober.Probe(probeCtx, c.Website)
		cancel()

		c.Liveness = string(probe.Liveness)

		if probe.Liveness == LivenessAlive {
			// Step 2: Fetch homepage.
			home := e.fetchWithTimeout(ctx, c.Website)
			if home != nil {
				crawledPages = append(crawledPages, home)

				// Step 3: Homepage-first — check if we already have enough info.
				// LinkedIn metadata counts too, so assess against the full profile.
				if !hasSufficientInfo(c) {
					// Step 4: Crawl additional pages in priority order, stopping early.
					crawledURLs := make(map[string]bool)
					crawledURLs[home.URL] = true

					for _, pat := range crawlPriority {
						if hasSufficientInfo(c) {
							break // we have enough — stop crawling
						}
						if len(crawledPages) >= 6 { // absolute budget cap
							break
						}
						for _, link := range home.Links {
							if hasSufficientInfo(c) || len(crawledPages) >= 6 {
								break
							}
							if strings.Contains(strings.ToLower(link), pat) && !crawledURLs[link] {
								crawledURLs[link] = true
								page := e.fetchWithTimeout(ctx, link)
								if page != nil {
									crawledPages = append(crawledPages, page)
								}
							}
						}
					}
				}
			}
		}
	}

	// Prepare LLM payload
	payload := struct {
		Company  *merge.CandidateCompany `json:"company"`
		Websites []struct {
			URL      string `json:"url"`
			Title    string `json:"title"`
			Content  string `json:"content"`
		} `json:"websites"`
	}{
		Company: c,
	}

	for _, p := range crawledPages {
		payload.Websites = append(payload.Websites, struct {
			URL     string `json:"url"`
			Title   string `json:"title"`
			Content string `json:"content"`
		}{
			URL:     p.URL,
			Title:   p.Title,
			Content: p.Markdown,
		})
	}

	payloadBytes, _ := json.Marshal(payload)

	resp, err := e.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: enrichmentSystemPrompt,
		UserPrompt:   string(payloadBytes),
		MaxTokens:    2500,
		Temperature:  0.1,
	})
	if err != nil {
		return fmt.Errorf("enrichment LLM failure: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var extracted EnrichmentResult
	if err := json.Unmarshal([]byte(content), &extracted); err != nil {
		return fmt.Errorf("failed to unmarshal LLM enrichment output: %w, raw content: %q", err, content)
	}

	// Extract values and set them on the CandidateCompany object (Canonical object)
	setStringField := func(field string, ef ExtractedField, current *string) {
		if valStr, ok := ef.Value.(string); ok && valStr != "" {
			*current = valStr
		}
	}

	setStringField("description", extracted.Description, &c.Description)
	setStringField("business_model", extracted.BusinessModel, &c.BusinessModel)
	setStringField("industry", extracted.Industry, &c.Industry)
	setStringField("employee_size", extracted.EmployeeSize, &c.EmployeeCount)
	setStringField("headquarters", extracted.Headquarters, &c.Headquarters)
	if c.Location == "" {
		setStringField("geography", extracted.Geography, &c.Location)
	}

	// Merge technologies into c.Technologies and Specialties
	if techList, ok := extracted.Technologies.Value.([]interface{}); ok {
		for _, t := range techList {
			if tStr, ok := t.(string); ok && tStr != "" {
				c.Technologies = appendUnique(c.Technologies, tStr)
				c.Specialities = appendUnique(c.Specialities, tStr)
			}
		}
	}

	// Products & Services
	if prodList, ok := extracted.Products.Value.([]interface{}); ok {
		for _, p := range prodList {
			if pStr, ok := p.(string); ok && pStr != "" {
				c.Products = appendUnique(c.Products, pStr)
			}
		}
	}
	if servList, ok := extracted.Services.Value.([]interface{}); ok {
		for _, s := range servList {
			if sStr, ok := s.(string); ok && sStr != "" {
				c.Services = appendUnique(c.Services, sStr)
			}
		}
	}

	// Buying Signals
	for _, sig := range extracted.BuyingSignals {
		if sig.Statement != "" {
			c.BuyingSignals = appendUnique(c.BuyingSignals, sig.Statement)
			c.Signals = appendUnique(c.Signals, fmt.Sprintf("[%s] %s", sig.SignalType, sig.Statement))
		}
	}

	// Populate timestamps and confidence
	c.ExtractionTimestamp = time.Now().UTC().Format(time.RFC3339)
	c.ExtractionConfidence = calculateWeightedConfidence(extracted)

	// Populate FieldProvenance
	if c.FieldProvenance == nil {
		c.FieldProvenance = make(map[string]parser.FieldProvenance)
	}

	setProvenance := func(fieldName string, ef ExtractedField) {
		val := fmt.Sprintf("%v", ef.Value)
		if ef.Value == nil || val == "" || val == "[]" {
			return
		}
		sourceURL := ef.SourceURL
		if sourceURL == "" {
			sourceURL = c.LinkedInURL
		}
		domain := ""
		u, err := url.Parse(sourceURL)
		if err == nil {
			domain = strings.TrimPrefix(u.Host, "www.")
		}
		c.FieldProvenance[fieldName] = parser.FieldProvenance{
			SourceURL:    sourceURL,
			SourceDomain: domain,
			Extractor:    "LLM Enrichment Engine",
			Confidence:   ef.Confidence,
		}
	}

	setProvenance("description", extracted.Description)
	setProvenance("business_model", extracted.BusinessModel)
	setProvenance("industry", extracted.Industry)
	setProvenance("employees", extracted.EmployeeSize)
	setProvenance("headquarters", extracted.Headquarters)
	setProvenance("location", extracted.Geography)
	setProvenance("technologies", extracted.Technologies)
	setProvenance("products", extracted.Products)
	setProvenance("services", extracted.Services)

	return nil
}

func appendUnique(arr []string, term string) []string {
	termLower := strings.ToLower(strings.TrimSpace(term))
	for _, val := range arr {
		if strings.ToLower(strings.TrimSpace(val)) == termLower {
			return arr
		}
	}
	return append(arr, term)
}

func calculateWeightedConfidence(r EnrichmentResult) int {
	fields := []ExtractedField{
		r.Description,
		r.BusinessModel,
		r.Industry,
		r.EmployeeSize,
		r.Headquarters,
	}
	sum := 0
	count := 0
	for _, f := range fields {
		if f.Confidence > 0 {
			sum += f.Confidence
			count++
		}
	}
	if count == 0 {
		return 80 // default baseline
	}
	return sum / count
}
