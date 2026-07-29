// Package clay maps campaign ICP to Clay-shaped lead queries and person leads
// into the existing warm-lead / contacts path. Live Clay HTTP is optional
// (CLAY_API_KEY); export + ingest mapping work offline.
package clay

import (
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Signal priorities for Clay-sourced leads (must match product / signalstore).
// Product discovery: job_change + hiring (open role) + icp_match (filler).
const (
	PriorityJobChange = 0
	PriorityHiring    = 1 // company hiring for ICP title (job/post proof)
	PriorityICPMatch  = 2 // Matches your ICP (people fit, no event proof)
)

// ExportRequest is the Clay-shaped payload derived from a validated campaign ICP.
// It is pure data: no network I/O.
type ExportRequest struct {
	CampaignID       string   `json:"campaign_id"`
	JobChangeMaxDays int      `json:"job_change_max_days"`
	Titles           []string `json:"titles"`
	Industries       []string `json:"industries"`
	// IndustryEntries carry requires_software_buyer for the company-fit gate.
	// Clay search still uses Industries labels only.
	IndustryEntries  []campaign.IndustryEntry `json:"industry_entries,omitempty"`
	Regions          []string                 `json:"regions"`
	CompanySizes     []string                 `json:"company_sizes,omitempty"`
	EmployeeMin      int                      `json:"employee_min,omitempty"`
	EmployeeMax      int                      `json:"employee_max,omitempty"`
	// CompetitorURLs kept for ICP / exclusions only - not used as a discovery signal.
	CompetitorURLs   []string `json:"competitor_urls,omitempty"`
	ExcludeCompanies []string `json:"exclude_companies,omitempty"`
	// EndMarkets / NeedTriggers gate company-fit beyond job titles.
	EndMarkets   []string `json:"end_markets,omitempty"`
	NeedTriggers []string `json:"need_triggers,omitempty"`
	// ObservableProxies drive company-first Clay search + company-fit proxy gate.
	// Public, verifiable stand-ins for need_triggers (About / website language).
	ObservableProxies []string `json:"observable_proxies,omitempty"`
	// MaxLeads caps enrichment volume (credit control).
	MaxLeads int `json:"max_leads,omitempty"`
	// Optimized marks credit-saving launch exports (trimmed facets / job_change-first).
	Optimized bool `json:"optimized,omitempty"`
	// Queries are ordered job_change → hiring (Matches your ICP).
	Queries []SignalQuery `json:"queries"`
	// PriorityOrder is explicit for clients/UI: first = highest.
	PriorityOrder []string `json:"priority_order"`
}

// SignalQuery describes one Clay/provider search for a signal kind.
type SignalQuery struct {
	SignalKind string   `json:"signal_kind"`
	Priority   int      `json:"priority"`
	// WindowDays is set for job_change (default 150).
	WindowDays int      `json:"window_days,omitempty"`
	Titles     []string `json:"titles,omitempty"`
	// CompetitorTarget is unused for discovery (legacy field on export JSON).
	CompetitorTarget string `json:"competitor_target,omitempty"`
	Description      string `json:"description"`
}

// Export builds a Clay export request from a campaign config.
// Returns an error if the ICP is incomplete (ValidateForClay).
func Export(cfg *campaign.CampaignConfig) (*ExportRequest, error) {
	if cfg == nil {
		return nil, fmt.Errorf("clay: campaign config is nil")
	}
	if err := cfg.ValidateForClay(); err != nil {
		return nil, fmt.Errorf("clay: ICP not ready for Clay: %w", err)
	}

	days := cfg.JobChangeMaxDays
	if days <= 0 {
		days = campaign.DefaultJobChangeMaxDays
	}

	sizes := make([]string, 0, len(cfg.IdealCustomer.CompanySizes))
	for _, s := range cfg.IdealCustomer.CompanySizes {
		sizes = append(sizes, string(s))
	}

	excl := append([]string{}, cfg.Exclusions.Companies...)
	excl = append(excl, cfg.Exclusions.Competitors...)

	req := &ExportRequest{
		CampaignID:       cfg.CampaignID,
		JobChangeMaxDays: days,
		Titles:           append([]string{}, cfg.DecisionMakerRoles...),
		Industries:       append([]string{}, cfg.IdealCustomer.Industries...),
		IndustryEntries:  append([]campaign.IndustryEntry{}, cfg.IdealCustomer.IndustryEntries...),
		Regions:          append([]string{}, cfg.IdealCustomer.Countries...),
		CompanySizes:     sizes,
		// Size = market labels only (SMB / Mid / Enterprise). No employee_min/max.
		EmployeeMin:      0,
		EmployeeMax:      0,
		CompetitorURLs:   append([]string{}, cfg.CompetitorURLs...),
		ExcludeCompanies:  excl,
		EndMarkets:        append([]string{}, cfg.IdealCustomer.EndMarkets...),
		NeedTriggers:      append([]string{}, cfg.IdealCustomer.NeedTriggers...),
		ObservableProxies: append([]string{}, cfg.IdealCustomer.ObservableProxies...),
		// Product discovery: three signals (Clay-only discovery, no LinkedIn crawl).
		PriorityOrder: []string{
			signalstore.KindJobChange,
			signalstore.KindHiring,   // company hiring for ICP title + proof
			signalstore.KindICPMatch, // Matches your ICP filler
		},
	}

	// 1) Job change ≤ window (default 150d)
	req.Queries = append(req.Queries, SignalQuery{
		SignalKind:  signalstore.KindJobChange,
		Priority:    PriorityJobChange,
		WindowDays:  days,
		Titles:      append([]string{}, cfg.DecisionMakerRoles...),
		Description: fmt.Sprintf("People with ICP titles who changed jobs within %d days", days),
	})

	// 2) Hiring: companies posting open roles matching ICP titles (proof = job URL)
	req.Queries = append(req.Queries, SignalQuery{
		SignalKind:  signalstore.KindHiring,
		Priority:    PriorityHiring,
		Titles:      append([]string{}, cfg.DecisionMakerRoles...),
		Description: "Companies hiring for ICP titles; decision-makers at those companies",
	})

	// 3) Matches your ICP (people fit without job-change window or hiring proof)
	req.Queries = append(req.Queries, SignalQuery{
		SignalKind:  signalstore.KindICPMatch,
		Priority:    PriorityICPMatch,
		Titles:      append([]string{}, cfg.DecisionMakerRoles...),
		Description: "People who match ICP titles / firmographics (Matches your ICP)",
	})

	return req, nil
}

// SignalPriority returns product priority for a signal kind (lower = higher).
func SignalPriority(kind string) int {
	return signalstore.Priority(kind)
}
