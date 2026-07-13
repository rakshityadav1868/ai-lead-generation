// Package emailfinder resolves emails for known people (ICP.PersonURLs) via a
// cheap waterfall of per-lookup finder APIs, replacing Coresignal's collect-based
// enrichment. Each finder is tried in order; the first verified hit wins and the
// rest are skipped, so an average lookup costs a fraction of a Coresignal credit.
//
// All three finders take the same input (a LinkedIn profile URL) and answer with
// email + status, so adding a fourth is a matter of implementing one more
// waterfallStep — no caller changes.
package emailfinder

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

// step is one finder in the waterfall: given a LinkedIn URL, return a person if
// found. ok=false (no error) means "no match" — try the next step.
type step struct {
	name string
	find func(ctx context.Context, http *http.Client, linkedinURL string) (provider.Person, bool, error)
}

// Provider is the email waterfall adapter.
type Provider struct {
	http  *http.Client
	steps []step
}

// Option configures the provider.
type Option func(*Provider)

// WithHTTPClient injects a client (tests / custom timeouts).
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.http = c } }

// New builds the waterfall from whichever finder API keys are non-empty, in
// cheapest-first order: Findymail, then Prospeo, then Anymailfinder. Pass "" for
// a key to skip that finder.
func New(findymailKey, prospeoKey, anymailfinderKey string, opts ...Option) *Provider {
	p := &Provider{http: &http.Client{Timeout: 30 * time.Second}}
	for _, o := range opts {
		o(p)
	}
	if k := strings.TrimSpace(findymailKey); k != "" {
		p.steps = append(p.steps, step{name: "findymail", find: findymailLookup(k)})
	}
	if k := strings.TrimSpace(prospeoKey); k != "" {
		p.steps = append(p.steps, step{name: "prospeo", find: prospeoLookup(k)})
	}
	if k := strings.TrimSpace(anymailfinderKey); k != "" {
		p.steps = append(p.steps, step{name: "anymailfinder", find: anymailfinderLookup(k)})
	}
	return p
}

func (p *Provider) Name() string { return "emailfinder" }

func (p *Provider) Capabilities() []provider.Capability {
	if len(p.steps) == 0 {
		return nil
	}
	return []provider.Capability{provider.EnrichPerson, provider.FindEmails}
}

// Fetch resolves an email for each ICP.PersonURLs seed, trying each waterfall
// step in order and stopping at the first hit. One seed failing never blocks
// the rest (best-effort, matching every other provider in this layer).
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	switch req.Capability {
	case provider.EnrichPerson, provider.FindEmails:
	default:
		return provider.FetchResult{}, provider.ErrUnsupported
	}
	if len(p.steps) == 0 {
		return provider.FetchResult{}, nil
	}
	people := make([]provider.Person, 0, len(req.ICP.PersonURLs))
	var cost float64
	for _, seed := range req.ICP.PersonURLs {
		seed = strings.TrimSpace(seed)
		if seed == "" {
			continue
		}
		for _, s := range p.steps {
			person, ok, err := s.find(ctx, p.http, seed)
			if err != nil || !ok {
				continue // try the next, cheaper-already-spent step
			}
			person.LinkedInURL = seed
			person.Sources = []string{"emailfinder:" + s.name}
			people = append(people, person)
			cost += stepCost(s.name)
			break
		}
	}
	return provider.FetchResult{People: people, Cost: cost}, nil
}

// stepCost estimates USD spend per successful lookup, for orchestrator budgeting.
func stepCost(name string) float64 {
	switch name {
	case "findymail":
		return 0.01
	case "prospeo":
		return 0.02
	case "anymailfinder":
		return 0.02
	default:
		return 0.02
	}
}

// --- Findymail ---------------------------------------------------------------

func findymailLookup(apiKey string) func(context.Context, *http.Client, string) (provider.Person, bool, error) {
	return func(ctx context.Context, hc *http.Client, linkedinURL string) (provider.Person, bool, error) {
		body, _ := json.Marshal(map[string]string{"linkedin_url": linkedinURL})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://app.findymail.com/api/search/business-profile", bytes.NewReader(body))
		if err != nil {
			return provider.Person{}, false, err
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Content-Type", "application/json")
		raw, status, err := do(hc, req)
		if err != nil {
			return provider.Person{}, false, err
		}
		if status != 200 {
			return provider.Person{}, false, nil
		}
		var out struct {
			Payload struct {
				Contact struct {
					Name   string `json:"name"`
					Email  string `json:"email"`
					Domain string `json:"domain"`
				} `json:"contact"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return provider.Person{}, false, err
		}
		if out.Payload.Contact.Email == "" {
			return provider.Person{}, false, nil
		}
		return provider.Person{
			FullName:      out.Payload.Contact.Name,
			Email:         out.Payload.Contact.Email,
			EmailStatus:   "verified",
			CompanyDomain: out.Payload.Contact.Domain,
		}, true, nil
	}
}

// --- Prospeo -------------------------------------------------------------

func prospeoLookup(apiKey string) func(context.Context, *http.Client, string) (provider.Person, bool, error) {
	return func(ctx context.Context, hc *http.Client, linkedinURL string) (provider.Person, bool, error) {
		body, _ := json.Marshal(map[string]string{"url": linkedinURL})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://api.prospeo.io/enrich-person", bytes.NewReader(body))
		if err != nil {
			return provider.Person{}, false, err
		}
		req.Header.Set("X-KEY", apiKey)
		req.Header.Set("Content-Type", "application/json")
		raw, status, err := do(hc, req)
		if err != nil {
			return provider.Person{}, false, err
		}
		if status != 200 {
			return provider.Person{}, false, nil
		}
		var out struct {
			Response struct {
				Email struct {
					Email  string `json:"email"`
					Status string `json:"email_status"`
				} `json:"email"`
				Person struct {
					FullName string `json:"full_name"`
				} `json:"person"`
				Company struct {
					Domain string `json:"domain"`
				} `json:"company"`
			} `json:"response"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return provider.Person{}, false, err
		}
		if out.Response.Email.Email == "" {
			return provider.Person{}, false, nil
		}
		status2 := out.Response.Email.Status
		if status2 == "" {
			status2 = "inferred"
		}
		return provider.Person{
			FullName:      out.Response.Person.FullName,
			Email:         out.Response.Email.Email,
			EmailStatus:   status2,
			CompanyDomain: out.Response.Company.Domain,
		}, true, nil
	}
}

// --- Anymailfinder ---------------------------------------------------------

func anymailfinderLookup(apiKey string) func(context.Context, *http.Client, string) (provider.Person, bool, error) {
	return func(ctx context.Context, hc *http.Client, linkedinURL string) (provider.Person, bool, error) {
		body, _ := json.Marshal(map[string]string{"linkedin_url": linkedinURL})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://api.anymailfinder.com/v5.1/find-email/linkedin-url", bytes.NewReader(body))
		if err != nil {
			return provider.Person{}, false, err
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Content-Type", "application/json")
		raw, status, err := do(hc, req)
		if err != nil {
			return provider.Person{}, false, err
		}
		if status != 200 {
			return provider.Person{}, false, nil
		}
		var out struct {
			Email   string `json:"email"`
			Domain  string `json:"domain"`
			Success bool   `json:"success"`
			Person  struct {
				Name string `json:"name"`
			} `json:"person"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return provider.Person{}, false, err
		}
		if !out.Success || out.Email == "" {
			return provider.Person{}, false, nil
		}
		return provider.Person{
			FullName:      out.Person.Name,
			Email:         out.Email,
			EmailStatus:   "verified",
			CompanyDomain: out.Domain,
		}, true, nil
	}
}

// do performs the request and returns the body + status code, capping the
// response so a misbehaving finder can't exhaust memory.
func do(hc *http.Client, req *http.Request) ([]byte, int, error) {
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("emailfinder: call: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, 0, fmt.Errorf("emailfinder: read response: %w", err)
	}
	return raw, resp.StatusCode, nil
}
