// Package apollo adapts Apollo.io's People Search API to the provider interface.
// Apollo is a large pre-built B2B database — one query with ICP filters returns
// people + their organizations with emails, no scraping and no LinkedIn account.
// It is the fast "breadth" source; pair it with HarvestAPI for live freshness.
//
// Auth is a single API key (APOLLO_API_KEY). Note Apollo's terms restrict
// redistributing its data — fine for validating the MVP, but for a production
// SaaS that shows data to customers, swap this adapter for a redistribution-
// licensed provider (PDL/Coresignal) behind the same interface.
package apollo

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

const defaultBase = "https://api.apollo.io"

// Provider is the Apollo adapter.
type Provider struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

// Option configures the provider.
type Option func(*Provider)

// WithBaseURL overrides the API base (tests).
func WithBaseURL(u string) Option { return func(p *Provider) { p.baseURL = u } }

// WithHTTPClient injects a client (tests).
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.http = c } }

// New builds an Apollo provider from an API key (APOLLO_API_KEY).
func New(apiKey string, opts ...Option) *Provider {
	p := &Provider{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: defaultBase,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *Provider) Name() string { return "apollo" }

// Capabilities: Apollo serves ICP people + company search, decision-maker
// lookup, and email resolution from its database.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.SearchPeople,
		provider.SearchCompanies,
		provider.FindDecisionMakers,
		provider.FindEmails,
	}
}

// Fetch dispatches by capability. All of these reuse the people-search endpoint
// (companies are derived from the people's orgs, emails come inline), so one
// call satisfies the product's "people of a company by ICP" goal.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if p.apiKey == "" {
		return provider.FetchResult{}, fmt.Errorf("apollo: APOLLO_API_KEY not set")
	}
	switch req.Capability {
	case provider.SearchPeople, provider.SearchCompanies, provider.FindDecisionMakers, provider.FindEmails:
		return p.searchPeople(ctx, req.ICP)
	default:
		return provider.FetchResult{}, provider.ErrUnsupported
	}
}

// apolloSearchRequest maps the ICP subset Apollo understands. Fields left empty
// are omitted so Apollo applies no filter for them.
type apolloSearchRequest struct {
	PersonTitles      []string `json:"person_titles,omitempty"`
	PersonSeniorities []string `json:"person_seniorities,omitempty"`
	OrgLocations      []string `json:"organization_locations,omitempty"`
	OrgNumEmployees   []string `json:"organization_num_employees_ranges,omitempty"`
	Keywords          string   `json:"q_keywords,omitempty"`
	Page              int      `json:"page"`
	PerPage           int      `json:"per_page"`
}

type apolloSearchResponse struct {
	People []apolloPerson `json:"people"`
}

type apolloPerson struct {
	Name        string           `json:"name"`
	FirstName   string           `json:"first_name"`
	LastName    string           `json:"last_name"`
	Title       string           `json:"title"`
	Email       string           `json:"email"`
	EmailStatus string           `json:"email_status"`
	LinkedInURL string           `json:"linkedin_url"`
	Seniority   string           `json:"seniority"`
	City        string           `json:"city"`
	State       string           `json:"state"`
	Country     string           `json:"country"`
	Org         *apolloOrg       `json:"organization"`
}

type apolloOrg struct {
	Name          string `json:"name"`
	WebsiteURL    string `json:"website_url"`
	PrimaryDomain string `json:"primary_domain"`
	Industry      string `json:"industry"`
	Founded       int    `json:"founded_year"`
	EstNumEmp     int    `json:"estimated_num_employees"`
	LinkedInURL   string `json:"linkedin_url"`
	City          string `json:"city"`
	Country       string `json:"country"`
}

func (p *Provider) searchPeople(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	perPage := icp.MaxPeople
	if perPage <= 0 || perPage > 100 {
		perPage = 25
	}
	body := apolloSearchRequest{
		PersonTitles:      append(append([]string{}, icp.Titles...), icp.Roles...),
		PersonSeniorities: icp.Seniorities,
		OrgLocations:      icp.Locations,
		OrgNumEmployees:   icp.CompanySizes,
		Keywords:          strings.Join(icp.Keywords, " "),
		Page:              1,
		PerPage:           perPage,
	}

	buf, err := json.Marshal(body)
	if err != nil {
		return provider.FetchResult{}, fmt.Errorf("apollo: marshal: %w", err)
	}
	url := p.baseURL + "/api/v1/mixed_people/search"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return provider.FetchResult{}, fmt.Errorf("apollo: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Cache-Control", "no-cache")
	httpReq.Header.Set("X-Api-Key", p.apiKey)

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return provider.FetchResult{}, fmt.Errorf("apollo: call: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return provider.FetchResult{}, fmt.Errorf("apollo: status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var parsed apolloSearchResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return provider.FetchResult{}, fmt.Errorf("apollo: decode: %w", err)
	}

	people := make([]provider.Person, 0, len(parsed.People))
	companies := make([]provider.Company, 0, len(parsed.People))
	for _, ap := range parsed.People {
		person, comp := mapApollo(ap)
		if person.FullName == "" && person.LinkedInURL == "" {
			continue
		}
		people = append(people, person)
		if comp != nil {
			companies = append(companies, *comp)
		}
	}
	return provider.FetchResult{
		People:    people,
		Companies: companies,
		Cost:      float64(len(people)) * 1.0 / 1000.0, // rough credit estimate
	}, nil
}

func mapApollo(ap apolloPerson) (provider.Person, *provider.Company) {
	name := ap.Name
	if name == "" {
		name = strings.TrimSpace(ap.FirstName + " " + ap.LastName)
	}
	email, emailStatus := cleanEmail(ap.Email, ap.EmailStatus)
	person := provider.Person{
		FullName:    name,
		Title:       ap.Title,
		LinkedInURL: ap.LinkedInURL,
		Email:       email,
		EmailStatus: emailStatus,
		Seniority:   ap.Seniority,
		Location:    strings.Trim(strings.Join(nonEmpty(ap.City, ap.State, ap.Country), ", "), ", "),
	}
	var comp *provider.Company
	if ap.Org != nil {
		person.CompanyName = ap.Org.Name
		person.CompanyDomain = firstNonEmpty(ap.Org.PrimaryDomain, ap.Org.WebsiteURL)
		person.CompanyLinkedIn = ap.Org.LinkedInURL
		comp = &provider.Company{
			Domain:       firstNonEmpty(ap.Org.PrimaryDomain, ap.Org.WebsiteURL),
			Website:      ap.Org.WebsiteURL,
			Name:         ap.Org.Name,
			Industry:     ap.Org.Industry,
			LinkedInURL:  ap.Org.LinkedInURL,
			Location:     strings.Trim(strings.Join(nonEmpty(ap.Org.City, ap.Org.Country), ", "), ", "),
		}
		if ap.Org.Founded > 0 {
			comp.Founded = itoa(ap.Org.Founded)
		}
		if ap.Org.EstNumEmp > 0 {
			comp.EmployeeSize = itoa(ap.Org.EstNumEmp)
		}
	}
	return person, comp
}

// cleanEmail drops Apollo's masked placeholder emails (returned when a contact
// hasn't been "unlocked", e.g. "email_not_unlocked@domain.com") so we never
// surface a fake address, and normalizes the status.
func cleanEmail(raw, status string) (email, outStatus string) {
	e := strings.TrimSpace(strings.ToLower(raw))
	if e == "" || strings.Contains(e, "email_not_unlocked") || strings.Contains(e, "not_unlocked") {
		return "", "unavailable"
	}
	return e, normalizeEmailStatus(status)
}

func normalizeEmailStatus(s string) string {
	switch strings.ToLower(s) {
	case "verified":
		return "verified"
	case "guessed", "unverified":
		return "inferred"
	case "":
		return ""
	default:
		return "inferred"
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func nonEmpty(vals ...string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func itoa(i int) string {
	return fmt.Sprintf("%d", i)
}
