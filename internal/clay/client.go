package clay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Finder finds person leads for an ExportRequest.
type Finder interface {
	FindLeads(ctx context.Context, req *ExportRequest) ([]PersonLead, error)
}

// EnvClient loads real leads in this order:
//  1. Clay Public API people search (CLAY_API_KEY / CLAY_PUBLIC_API_KEY) - primary
//  2. CLAY_LEADS_FILE JSON
//  3. CLAY_FIND_URL custom webhook
//
// Never invents fake people. Never hits the old non-existent /v1/people/search.
type EnvClient struct {
	APIKey    string
	FindURL   string
	LeadsFile string
	HTTP      *http.Client
}

// NewEnvClient builds a client from environment.
func NewEnvClient() *EnvClient {
	key := strings.TrimSpace(os.Getenv("CLAY_PUBLIC_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("CLAY_API_KEY"))
	}
	return &EnvClient{
		APIKey:    key,
		FindURL:   strings.TrimSpace(os.Getenv("CLAY_FIND_URL")),
		LeadsFile: strings.TrimSpace(os.Getenv("CLAY_LEADS_FILE")),
		HTTP:      &http.Client{Timeout: 90 * time.Second},
	}
}

// LiveConfigured is true when any real pull path is set.
func (c *EnvClient) LiveConfigured() bool {
	if c == nil {
		return false
	}
	return c.APIKey != "" || c.LeadsFile != "" || c.FindURL != ""
}

// FindLeads returns real person leads (Public API, file, or webhook).
func (c *EnvClient) FindLeads(ctx context.Context, req *ExportRequest) ([]PersonLead, error) {
	if c == nil {
		return nil, nil
	}
	if req == nil {
		return nil, fmt.Errorf("clay: export request is nil")
	}
	max := req.MaxLeads
	if max <= 0 {
		max = DefaultMaxLeads
	}
	// Free Clay plan: 50 results per search. Default 30 keeps headroom after title filter.
	if max > 50 {
		max = 50
	}

	// 1) Clay Public API — product default is company-first:
	//    ICP companies (with description) → company-fit → people at survivors.
	//    CLAY_COMPANY_FIRST=0 falls back to legacy people-first search.
	if c.APIKey != "" {
		pc := NewPublicClient(c.APIKey)
		if c.HTTP != nil {
			pc.HTTP = c.HTTP
		}
		if companyFirstEnabled() {
			leads, err := pc.SearchCompanyFirst(ctx, req, max)
			if err == nil && len(leads) > 0 {
				return CapLeads(leads, max), nil
			}
			// Do not burn more credits when Clay plan quota is exhausted.
			if err != nil && isPlanLimitErr(err) {
				return nil, err
			}
			// Soft-fallback if companies API unsupported on plan / 0 rows.
			// Annotate note path via error prefix for job clay_note diagnostics.
			peopleLeads, perr := pc.SearchPeople(ctx, req, max)
			if perr == nil && len(peopleLeads) > 0 {
				// Tag first lead snippet only if empty — keep fallback visible in notes via length.
				_ = err // company-first err ignored when people-first succeeds
				return CapLeads(peopleLeads, max), nil
			}
			if perr != nil && isPlanLimitErr(perr) {
				return nil, perr
			}
			if err != nil {
				return nil, fmt.Errorf("company-first failed (%v); people-first failed: %w", err, perr)
			}
			if perr != nil {
				return nil, perr
			}
			return nil, nil
		}
		leads, err := pc.SearchPeople(ctx, req, max)
		if err != nil {
			return nil, err
		}
		return CapLeads(leads, max), nil
	}

	// 2) Local JSON file of real exported rows
	if c.LeadsFile != "" {
		leads, err := LoadLeadsFile(c.LeadsFile)
		if err != nil {
			return nil, fmt.Errorf("clay: leads file: %w", err)
		}
		return CapLeads(leads, max), nil
	}

	// 3) Custom webhook that returns { "leads": [...] }
	if c.FindURL != "" {
		return c.findViaURL(ctx, req, max)
	}

	return nil, nil
}

func (c *EnvClient) findViaURL(ctx context.Context, req *ExportRequest, max int) ([]PersonLead, error) {
	body, err := json.Marshal(map[string]any{
		"export":    req,
		"mode":      "people_signals",
		"limit":     max,
		"max_leads": max,
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.FindURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		httpReq.Header.Set("clay-api-key", c.APIKey)
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("clay: find URL failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("clay: find URL status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	leads, err := ParseLeadsJSON(raw)
	if err != nil {
		return nil, err
	}
	return CapLeads(leads, max), nil
}

// LoadLeadsFile reads PersonLead rows from disk.
func LoadLeadsFile(path string) ([]PersonLead, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseLeadsJSON(raw)
}

// ParseLeadsJSON accepts [ {...} ] or { "leads": [...] }.
func ParseLeadsJSON(raw []byte) ([]PersonLead, error) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 {
		return nil, nil
	}
	if raw[0] == '[' {
		var leads []PersonLead
		if err := json.Unmarshal(raw, &leads); err != nil {
			return nil, err
		}
		return SortPersonLeads(leads), nil
	}
	var wrap struct {
		Leads   []PersonLead `json:"leads"`
		Results []PersonLead `json:"results"`
		Data    []PersonLead `json:"data"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	switch {
	case len(wrap.Leads) > 0:
		return SortPersonLeads(wrap.Leads), nil
	case len(wrap.Results) > 0:
		return SortPersonLeads(wrap.Results), nil
	case len(wrap.Data) > 0:
		return SortPersonLeads(wrap.Data), nil
	default:
		return nil, nil
	}
}

// FixtureClient is for unit tests only - not used in production launch.
type FixtureClient struct {
	Leads []PersonLead
	Err   error
}

func (f FixtureClient) FindLeads(ctx context.Context, req *ExportRequest) ([]PersonLead, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return SortPersonLeads(f.Leads), nil
}

// ConfigHint explains why people search returned no results (ops / logs only).
func ConfigHint() string {
	c := NewEnvClient()
	if c.APIKey != "" {
		return "People-search API key is set but returned no results - verify the key and ICP filters."
	}
	if c.LeadsFile != "" {
		return "using leads file for discovery"
	}
	if c.FindURL != "" {
		return "using find webhook for discovery"
	}
	return "People-search API key is not configured."
}
