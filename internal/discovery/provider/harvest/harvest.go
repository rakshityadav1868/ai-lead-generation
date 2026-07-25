// Package harvest adapts HarvestAPI's LinkedIn actors on Apify to the provider
// interface. It talks to Apify's "run-actor-synchronously and return the
// dataset" endpoint, so one HTTP call in → normalized canonical records out.
//
// Two actors are wired:
//   - linkedin-profile-search  → SearchPeople (find people by ICP filters)
//   - linkedin-profile-scraper → EnrichPerson / EnrichEmail (URL/handle → detail)
//
// No LinkedIn account or cookie is required - HarvestAPI runs the scraping
// infrastructure, so there is zero ban risk on our side. Auth is a single Apify
// API token (APIFY_TOKEN), never a LinkedIn credential.
package harvest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

const (
	defaultBase           = "https://api.apify.com/v2"
	profileSearchActorID  = "harvestapi~linkedin-profile-search"
	profileScraperActorID = "harvestapi~linkedin-profile-scraper"
	// companyDetailActorID scrapes a company's LinkedIn page (no cookies, bulk) to
	// backfill website/industry/description - the firmographics profile-search omits.
	companyDetailActorID = "harvestapi~linkedin-company"
	// maxCompanyEnrich caps the bulk company scrape so one discovery can't blow the
	// Apify budget on a huge people set.
	maxCompanyEnrich = 30
)

// Provider is the HarvestAPI/Apify adapter.
type Provider struct {
	token   string
	baseURL string
	http    *http.Client
	// withEmail toggles the $10/1k email-search mode on the profile scraper.
	withEmail bool
	// Actor IDs are overridable so a vendor slug rename is config, not a redeploy.
	searchActor  string
	scraperActor string
	companyActor string
	// enrichCompanies backfills company firmographics (website/industry/description)
	// from each person's company LinkedIn URL so the qualifier has real data to judge.
	enrichCompanies bool
}

// Option configures the provider.
type Option func(*Provider)

// WithEmailSearch enables HarvestAPI's email finding (billed higher, adaptive).
func WithEmailSearch(on bool) Option { return func(p *Provider) { p.withEmail = on } }

// WithBaseURL overrides the Apify base (tests).
func WithBaseURL(u string) Option { return func(p *Provider) { p.baseURL = u } }

// WithHTTPClient injects a client (tests / custom timeouts).
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.http = c } }

// WithSearchActor / WithScraperActor override the Apify actor IDs (in case the
// vendor renames a slug - no redeploy needed, just config).
func WithSearchActor(id string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(id) != "" {
			p.searchActor = id
		}
	}
}
func WithScraperActor(id string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(id) != "" {
			p.scraperActor = id
		}
	}
}

// WithCompanyActor overrides the company-detail actor ID.
func WithCompanyActor(id string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(id) != "" {
			p.companyActor = id
		}
	}
}

// WithCompanyEnrich toggles the post-search company firmographic backfill.
func WithCompanyEnrich(on bool) Option { return func(p *Provider) { p.enrichCompanies = on } }

// New builds a HarvestAPI provider. token is the Apify API token (APIFY_TOKEN).
func New(token string, opts ...Option) *Provider {
	p := &Provider{
		token:           strings.TrimSpace(token),
		baseURL:         defaultBase,
		http:            &http.Client{Timeout: 120 * time.Second},
		searchActor:     profileSearchActorID,
		scraperActor:    profileScraperActorID,
		companyActor:    companyDetailActorID,
		enrichCompanies: true,
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *Provider) Name() string { return "harvestapi" }

// Capabilities: HarvestAPI is our live-LinkedIn people source + enrichment.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.SearchPeople,
		provider.FindDecisionMakers,
		provider.EnrichPerson,
		provider.FindEmails,
		provider.FindLinkedInSignals,
	}
}

// Fetch dispatches to the right actor for the requested capability.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if p.token == "" {
		return provider.FetchResult{}, fmt.Errorf("harvest: APIFY_TOKEN not set")
	}
	switch req.Capability {
	case provider.SearchPeople, provider.FindDecisionMakers:
		return p.searchPeople(ctx, req.ICP)
	case provider.EnrichPerson, provider.FindEmails:
		return p.enrichPeople(ctx, req.ICP, req.Capability == provider.FindEmails)
	case provider.FindLinkedInSignals:
		// Signals piggyback on enrichment output (recentPosts) when we have seeds.
		if len(req.ICP.PersonURLs) == 0 && len(req.ICP.PersonHandles) == 0 {
			return provider.FetchResult{}, nil
		}
		return p.enrichPeople(ctx, req.ICP, false)
	default:
		return provider.FetchResult{}, provider.ErrUnsupported
	}
}

// searchPeople runs the profile-search actor with ICP filters mapped to its
// input schema, returning canonical people.
func (p *Provider) searchPeople(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	// The Apify linkedin-profile-search actor expects a SHORT, job-title style
	// searchQuery (e.g. "Head of Growth" or "CTO SaaS") - NOT planner sentences.
	// icp.Keywords are the full planner query strings (too long, causes 0 results
	// or was hitting the 300-char 400 error). Use only Titles here; the
	// structured filters (currentJobTitles, locations, industries) are passed
	// separately below.
	var rawQuery string
	var titleQuery string
	if len(icp.Titles) > 0 {
		var quoted []string
		length := 0
		for _, t := range icp.Titles {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			part := fmt.Sprintf(`"%s"`, t)
			if length+len(part)+4 > 100 {
				break
			}
			quoted = append(quoted, part)
			length += len(part) + 4
		}
		if len(quoted) > 0 {
			titleQuery = fmt.Sprintf("(%s)", strings.Join(quoted, " OR "))
		}
	}

	var industryQuery string
	if len(icp.Industries) > 0 {
		var quoted []string
		length := 0
		for _, ind := range icp.Industries {
			ind = strings.TrimSpace(ind)
			if ind == "" {
				continue
			}
			part := fmt.Sprintf(`"%s"`, ind)
			if length+len(part)+4 > 80 {
				break
			}
			quoted = append(quoted, part)
			length += len(part) + 4
		}
		if len(quoted) > 0 {
			industryQuery = fmt.Sprintf("(%s)", strings.Join(quoted, " OR "))
		}
	}

	if titleQuery != "" && industryQuery != "" {
		rawQuery = fmt.Sprintf("%s %s", titleQuery, industryQuery)
	} else if titleQuery != "" {
		rawQuery = titleQuery
	} else if industryQuery != "" {
		rawQuery = industryQuery
	} else {
		// Fallback to keywords
		for _, kw := range icp.Keywords {
			words := strings.Fields(kw)
			if len(words) > 3 {
				words = words[:3]
			}
			rawQuery = strings.Join(words, " ")
			if rawQuery != "" {
				break
			}
		}
		if len(rawQuery) > 100 {
			rawQuery = rawQuery[:100]
		}
	}

	input := map[string]any{
		"searchQuery": rawQuery,
		"maxItems":    clampMax(icp.MaxPeople, 100),
	}
	if len(icp.Titles) > 0 {
		input["currentJobTitles"] = icp.Titles
	}

	items, err := p.runActor(ctx, p.searchActor, input)
	if err != nil {
		return provider.FetchResult{}, err
	}
	people := make([]provider.Person, 0, len(items))
	for _, it := range items {
		if person, ok := mapProfile(it); ok {
			people = append(people, person)
		}
	}

	// Backfill company firmographics (website/industry/description) from each
	// person's company LinkedIn URL. profile-search returns only a company name +
	// LinkedIn URL, which leaves the downstream qualifier with nothing to judge
	// ("insufficient metadata"). One bulk company scrape fixes that; it also
	// stamps each person's CompanyDomain so people/companies merge on a real domain.
	companies := p.backfillCompanies(ctx, people)

	return provider.FetchResult{
		Companies: companies,
		People:    people,
		Cost:      costPeople(len(people), false) + costCompanies(len(companies)),
	}, nil
}

// enrichPeople runs the profile-scraper actor over the ICP's person seeds.
func (p *Provider) enrichPeople(ctx context.Context, icp provider.ICP, withEmail bool) (provider.FetchResult, error) {
	seeds := append(append([]string{}, icp.PersonURLs...), icp.PersonHandles...)
	if len(seeds) == 0 {
		return provider.FetchResult{}, nil
	}
	mode := "Profile details no email ($4 per 1k)"
	if withEmail || p.withEmail {
		mode = "Profile details + email search ($10 per 1k)"
	}
	input := map[string]any{
		"profileScraperMode": mode,
		"queries":            seeds,
	}
	items, err := p.runActor(ctx, p.scraperActor, input)
	if err != nil {
		return provider.FetchResult{}, err
	}
	people := make([]provider.Person, 0, len(items))
	for _, it := range items {
		if person, ok := mapProfile(it); ok {
			people = append(people, person)
		}
	}
	return provider.FetchResult{People: people, Cost: costPeople(len(people), withEmail || p.withEmail)}, nil
}

// runActor invokes Apify's run-sync-get-dataset-items endpoint: it starts the
// actor, waits for it to finish, and returns the dataset rows as raw JSON
// objects. This is the simplest correct integration - one blocking call.
func (p *Provider) runActor(ctx context.Context, actorID string, input map[string]any) ([]map[string]any, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("harvest: marshal input: %w", err)
	}
	url := fmt.Sprintf("%s/acts/%s/run-sync-get-dataset-items?token=%s",
		p.baseURL, actorID, p.token)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("harvest: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("harvest: call apify: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20)) // 64MB cap
	if err != nil {
		return nil, fmt.Errorf("harvest: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("harvest: apify status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("harvest: decode dataset: %w", err)
	}
	return items, nil
}

func clampMax(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

// costPeople estimates spend: $4/1k profiles, $10/1k with email.
func costPeople(n int, withEmail bool) float64 {
	per := 4.0
	if withEmail {
		per = 10.0
	}
	return float64(n) * per / 1000.0
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
