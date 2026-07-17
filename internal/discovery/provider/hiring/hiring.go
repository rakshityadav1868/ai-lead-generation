// Package hiring adapts a LinkedIn Jobs actor on Apify into the provider
// interface, serving the FindHiringSignals capability. It turns "who is hiring
// salespeople right now" into companies carrying a SignalHiring - the strongest
// buying-intent signal for a lead-generation product: a company building an
// outbound team needs pipeline, which is exactly what we sell.
//
// Unlike ICP title-search (which returns whoever *matches a title*), this source
// returns whoever is *doing something that implies intent* - it is additive to
// the normal people search, not a replacement.
//
// Auth is the same single Apify API token (APIFY_TOKEN) the harvest provider
// uses; no LinkedIn credential is involved. The actor slug and the hiring roles
// searched for are both config, so a vendor slug rename or a different target
// role is a settings change, not a redeploy.
package hiring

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
	// defaultJobsActor uses the curious_coder LinkedIn Jobs scraper which takes
	// LinkedIn search URLs as input (no paid subscription required).
	// Override with APIFY_JOBS_ACTOR for a different actor.
	defaultJobsActor = "curious_coder~linkedin-jobs-scraper"
	// defaultHiringRoles are the roles whose hiring implies the company is building
	// outbound / sales capacity - i.e. is in-market for lead generation.
	defaultHiringRoles = "SDR, BDR, Sales Development Representative, Account Executive"
	// maxRows caps the job pull so one discovery can't blow the Apify budget.
	maxRows = 100
)

// Provider is the Apify LinkedIn-Jobs adapter.
type Provider struct {
	token   string
	baseURL string
	http    *http.Client
	actor   string
	roles   []string
}

// Option configures the provider.
type Option func(*Provider)

// WithBaseURL overrides the Apify base (tests).
func WithBaseURL(u string) Option { return func(p *Provider) { p.baseURL = u } }

// WithHTTPClient injects a client (tests / custom timeouts).
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.http = c } }

// WithActor overrides the Apify jobs actor slug (vendor rename → config, not code).
func WithActor(id string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(id) != "" {
			p.actor = id
		}
	}
}

// WithRoles overrides the hiring roles searched for (comma-separated string).
func WithRoles(csv string) Option {
	return func(p *Provider) {
		if r := splitCSV(csv); len(r) > 0 {
			p.roles = r
		}
	}
}

// New builds a hiring provider. token is the Apify API token (APIFY_TOKEN).
func New(token string, opts ...Option) *Provider {
	p := &Provider{
		token:   strings.TrimSpace(token),
		baseURL: defaultBase,
		http:    &http.Client{Timeout: 360 * time.Second},
		actor:   defaultJobsActor,
		roles:   splitCSV(defaultHiringRoles),
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *Provider) Name() string { return "hiring-jobs" }

// Capabilities: this provider serves hiring intent only.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{provider.FindHiringSignals}
}

// Fetch runs the jobs actor and returns companies that are hiring for the target
// roles, each carrying a SignalHiring. The orchestrator's merge layer folds these
// onto the companies the people-search already surfaced (same LinkedIn URL), so a
// lead reads "…and they're hiring 3 SDRs" instead of just "matched ICP".
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if req.Capability != provider.FindHiringSignals {
		return provider.FetchResult{}, provider.ErrUnsupported
	}
	if p.token == "" || p.actor == "" {
		return provider.FetchResult{}, nil // not configured - silently contribute nothing
	}

	title := strings.Join(p.roles, " OR ")
	location := "United States"
	if len(req.ICP.Locations) > 0 {
		location = req.ICP.Locations[0]
	}
	rows := req.ICP.MaxCompanies
	if rows <= 0 || rows > maxRows {
		rows = maxRows
	}

	// curious_coder actor takes LinkedIn search URLs + maxItems
	searchURL := linkedInJobsURL(title, location)
	input := map[string]any{
		"urls":     []string{searchURL},
		"maxItems": rows,
	}
	items, err := p.runActor(ctx, input)
	if err != nil {
		return provider.FetchResult{}, err
	}

	companies := groupByCompany(items)
	return provider.FetchResult{Companies: companies, Cost: costJobs(len(items))}, nil
}

// groupByCompany collapses raw job rows into one Company per employer, attaching a
// SignalHiring per posting (deduped by role title so 3 identical posts don't spam).
func groupByCompany(items []map[string]any) []provider.Company {
	type acc struct {
		company provider.Company
		seen    map[string]struct{}
	}
	byKey := make(map[string]*acc)
	var order []string

	for _, it := range items {
		name := firstStr(it, "companyName", "company")
		li := firstStr(it, "companyLinkedinUrl", "companyUrl", "companyLink", "companyLinkedIn")
		jobTitle := firstStr(it, "title", "jobTitle", "position")
		jobURL := firstStr(it, "link", "jobUrl", "url", "jobLink") // curious_coder uses "link"
		if name == "" && li == "" {
			continue
		}
		key := normLinkedIn(li)
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(name))
		}
		a, ok := byKey[key]
		if !ok {
			a = &acc{
				company: provider.Company{Name: name, LinkedInURL: li},
				seen:    make(map[string]struct{}),
			}
			byKey[key] = a
			order = append(order, key)
		}
		if a.company.Name == "" {
			a.company.Name = name
		}
		if a.company.LinkedInURL == "" {
			a.company.LinkedInURL = li
		}
		roleKey := strings.ToLower(strings.TrimSpace(jobTitle))
		if roleKey == "" {
			continue
		}
		if _, dup := a.seen[roleKey]; dup {
			continue
		}
		a.seen[roleKey] = struct{}{}
		a.company.Signals = append(a.company.Signals, provider.Signal{
			Kind:       provider.SignalHiring,
			Text:       "Hiring: " + jobTitle,
			URL:        jobURL,
			Source:     "hiring-jobs",
			ObservedAt: time.Now(),
			Confidence: 0.7,
		})
	}

	out := make([]provider.Company, 0, len(order))
	for _, k := range order {
		a := byKey[k]
		a.company.Confidence = 0.55
		out = append(out, a.company)
	}
	return out
}

// runActor invokes Apify's run-sync-get-dataset-items endpoint (one blocking call
// in → dataset rows out), mirroring the harvest provider's integration.
func (p *Provider) runActor(ctx context.Context, input map[string]any) ([]map[string]any, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("hiring: marshal input: %w", err)
	}
	url := fmt.Sprintf("%s/acts/%s/run-sync-get-dataset-items?token=%s", p.baseURL, p.actor, p.token)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("hiring: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("hiring: call apify: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("hiring: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("hiring: apify status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("hiring: decode dataset: %w", err)
	}
	return items, nil
}

// costJobs estimates the jobs-scrape spend (≈ $5 per 1k rows; adjust to your actor).
func costJobs(n int) float64 { return float64(n) * 5.0 / 1000.0 }

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			if t := strings.TrimSpace(s); t != "" {
				return t
			}
		}
	}
	return ""
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func normLinkedIn(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	u = strings.TrimPrefix(u, "www.")
	return strings.TrimRight(u, "/")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// linkedInJobsURL builds a LinkedIn Jobs search URL from keyword(s) and a location
// string. The curious_coder actor (and most URL-based scrapers) accept this directly.
func linkedInJobsURL(keywords, location string) string {
	base := "https://www.linkedin.com/jobs/search/?"
	params := "keywords=" + urlEncode(keywords)
	if location != "" {
		params += "&location=" + urlEncode(location)
	}
	// f_JT=F = full-time; f_TPR=r2592000 = posted last 30 days
	params += "&f_JT=F&f_TPR=r2592000"
	return base + params
}

func urlEncode(s string) string {
	return strings.NewReplacer(
		" ", "+", "\"", "%22", "&", "%26", "=", "%3D",
	).Replace(s)
}
