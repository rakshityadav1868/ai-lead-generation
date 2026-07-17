// Package linkedinposts adapts HarvestAPI's LinkedIn post actors on Apify into
// the provider interface, serving FindLinkedInSignals - the two intent signals a
// static database cannot provide:
//
//   - Competitor post engagement: people who liked/commented on a competitor's
//     LinkedIn posts. Input = competitor company URLs (ICP.CompetitorURLs). One
//     call to the company-posts actor with scrapeReactions+scrapeComments enabled
//     returns each post plus the reactors/commenters as separate dataset rows.
//     Each engager becomes a Person carrying SignalPost.
//   - Public pain posts: people publicly posting about a pain point. Input = pain
//     keywords (ICP.Keywords). One call to the post-search actor. Each post author
//     becomes a Person carrying SignalPost.
//
// Auth is the same single Apify API token (APIFY_TOKEN) the harvest/hiring
// providers use - no LinkedIn credential, so no ban risk on our side. The actor
// slugs default to the (verified) harvestapi post actors and are overridable via
// APIFY_COMPANY_POSTS_ACTOR / APIFY_POST_SEARCH_ACTOR.
package linkedinposts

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
	defaultBase = "https://api.apify.com/v2"

	// Default actor slugs - verified to exist on the Apify store (harvestapi
	// family, "No Cookies"). Override with the env vars if a slug ever changes.
	defaultCompanyPostsActor = "harvestapi~linkedin-company-posts"
	defaultPostSearchActor   = "harvestapi~linkedin-post-search"

	// maxSearchQueryLen is LinkedIn's hard limit on one post-search query.
	maxSearchQueryLen = 85

	// Budget guards so one discovery can't blow the Apify bill.
	maxPostsPerCompany = 5
	maxEngagersPerPost = 25
	maxPainPosts       = 60
)

// Provider is the Apify LinkedIn-posts adapter.
type Provider struct {
	token   string
	baseURL string
	http    *http.Client

	companyPostsActor string
	postSearchActor   string
}

// Option configures the provider.
type Option func(*Provider)

// WithBaseURL overrides the Apify base (tests).
func WithBaseURL(u string) Option { return func(p *Provider) { p.baseURL = u } }

// WithHTTPClient injects a client (tests / custom timeouts).
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.http = c } }

// WithCompanyPostsActor / WithPostSearchActor override the actor slugs.
func WithCompanyPostsActor(id string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(id) != "" {
			p.companyPostsActor = id
		}
	}
}
func WithPostSearchActor(id string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(id) != "" {
			p.postSearchActor = id
		}
	}
}

// New builds a linkedinposts provider. token is the Apify API token (APIFY_TOKEN).
func New(token string, opts ...Option) *Provider {
	p := &Provider{
		token:             strings.TrimSpace(token),
		baseURL:           defaultBase,
		http:              &http.Client{Timeout: 300 * time.Second},
		companyPostsActor: defaultCompanyPostsActor,
		postSearchActor:   defaultPostSearchActor,
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *Provider) Name() string { return "linkedin-posts" }

// Capabilities: this provider serves the LinkedIn post-engagement signal only.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{provider.FindLinkedInSignals}
}

// Fetch runs both post signal flows and returns the union of engagers + pain-post
// authors, each carrying a SignalPost. A provider that isn't configured (no token)
// contributes nothing rather than erroring - it's a best-effort source.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if req.Capability != provider.FindLinkedInSignals {
		return provider.FetchResult{}, provider.ErrUnsupported
	}
	if p.token == "" {
		return provider.FetchResult{}, nil
	}

	var people []provider.Person
	var cost float64

	engagers, c1 := p.competitorEngagers(ctx, req.ICP)
	people = append(people, engagers...)
	cost += c1

	authors, c2 := p.painPostAuthors(ctx, req.ICP)
	people = append(people, authors...)
	cost += c2

	people = gateByICP(people, req.ICP)
	return provider.FetchResult{People: people, Cost: cost}, nil
}

// competitorEngagers scrapes each competitor's recent posts with reactions +
// comments enabled, then harvests the reactors/commenters as high-intent people.
// One actor call per competitor; the reactors/commenters come back as their own
// dataset rows alongside the post rows. Best-effort: a failed competitor is
// skipped, never fatal.
func (p *Provider) competitorEngagers(ctx context.Context, icp provider.ICP) ([]provider.Person, float64) {
	if len(icp.CompetitorURLs) == 0 {
		return nil, 0
	}
	var out []provider.Person
	var cost float64
	for _, competitor := range icp.CompetitorURLs {
		competitor = strings.TrimSpace(competitor)
		if competitor == "" {
			continue
		}
		items, err := p.runActor(ctx, p.companyPostsActor, map[string]any{
			"targetUrls":      []string{competitor},
			"maxPosts":        maxPostsPerCompany,
			"scrapeReactions": true,
			"maxReactions":    maxEngagersPerPost,
			"scrapeComments":  true,
			"maxComments":     maxEngagersPerPost,
		})
		if err != nil {
			continue
		}
		cost += costRows(len(items))
		for _, it := range items {
			if person, ok := mapEngager(it, competitor); ok {
				out = append(out, person)
			}
		}
	}
	return out, cost
}

// painPostAuthors keyword-searches public posts and returns their authors as
// high-intent people (they publicly described the problem we solve).
func (p *Provider) painPostAuthors(ctx context.Context, icp provider.ICP) ([]provider.Person, float64) {
	queries := searchQueries(icp.Keywords)
	if len(queries) == 0 {
		return nil, 0
	}
	items, err := p.runActor(ctx, p.postSearchActor, map[string]any{
		"searchQueries": queries,
		"maxPosts":      maxPainPosts,
		"postedLimit":   "month", // keep it fresh - recent pain is live intent
		"sortBy":        "date",
	})
	if err != nil {
		return nil, 0
	}
	var out []provider.Person
	for _, it := range items {
		if person, ok := mapAuthor(it); ok {
			out = append(out, person)
		}
	}
	return out, costRows(len(items))
}

// searchQueries normalizes ICP pain keywords into LinkedIn post-search queries,
// dropping blanks and truncating each to LinkedIn's 85-char ceiling.
func searchQueries(keywords []string) []string {
	var out []string
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		if len(kw) > maxSearchQueryLen {
			kw = kw[:maxSearchQueryLen]
		}
		out = append(out, kw)
	}
	return out
}

// runActor invokes Apify's run-sync-get-dataset-items endpoint (one blocking call
// in → dataset rows out), mirroring the harvest/hiring providers.
func (p *Provider) runActor(ctx context.Context, actorID string, input map[string]any) ([]map[string]any, error) {
	if strings.TrimSpace(actorID) == "" {
		return nil, fmt.Errorf("linkedinposts: actor not configured")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("linkedinposts: marshal input: %w", err)
	}
	url := fmt.Sprintf("%s/acts/%s/run-sync-get-dataset-items?token=%s", p.baseURL, actorID, p.token)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("linkedinposts: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("linkedinposts: call apify: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("linkedinposts: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("linkedinposts: apify status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("linkedinposts: decode dataset: %w", err)
	}
	return items, nil
}

// costRows estimates spend (≈ $2 per 1k rows for these actors).
func costRows(n int) float64 { return float64(n) * 2.0 / 1000.0 }
