package clay

import (
	"os"
	"strconv"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Defaults for Clay export / search (real Public API).
// Product keep target is 40–50 leads (1 person per company) after the strict
// gate. FIND COMPANIES pulls ≈ keep target (≤50) — see company_first.go.
const (
	// DefaultMaxLeads is the keep window (clamped to KeepLeadsTarget in discovery).
	DefaultMaxLeads      = DefaultKeepLeads // 50
	DefaultMaxTitles     = 16               // more titles → more free searches / fill rate
	DefaultMaxIndustries = 6
	DefaultMaxRegions    = 4 // e.g. US + UK + Canada + AU
	// DefaultMaxCompetitors keeps enough named competitors for exclusion gate.
	DefaultMaxCompetitors = 12
)

// ExportOptions controls how aggressive/cheap a Clay export is.
type ExportOptions struct {
	// MaxLeads caps person rows to pull/enrich (Clay credits).
	MaxLeads int
	// MaxTitles / MaxIndustries / MaxRegions trim ICP facets for cheaper search.
	MaxTitles     int
	MaxIndustries int
	MaxRegions    int
	// MaxCompetitors trims stored competitor URLs on the export payload only
	// (exclusions / display) - competitor is not a discovery signal.
	MaxCompetitors int
	// JobChangeOnly: only emit the job_change query (credit-saving / testing).
	// Default false - product discovery is job_change + Matches your ICP.
	JobChangeOnly bool
}

// OptionsFromEnv builds launch defaults from CLAY_* env vars.
//
//	CLAY_MAX_LEADS=50
//	CLAY_MAX_TITLES=8
//	CLAY_MAX_INDUSTRIES=3
//	CLAY_MAX_REGIONS=2
//	CLAY_JOB_CHANGE_ONLY=0   (default false - job_change + Matches your ICP)
func OptionsFromEnv() ExportOptions {
	opt := ExportOptions{
		MaxLeads:       envInt("CLAY_MAX_LEADS", DefaultMaxLeads),
		MaxTitles:      envInt("CLAY_MAX_TITLES", DefaultMaxTitles),
		MaxIndustries:  envInt("CLAY_MAX_INDUSTRIES", DefaultMaxIndustries),
		MaxRegions:     envInt("CLAY_MAX_REGIONS", DefaultMaxRegions),
		MaxCompetitors: envInt("CLAY_MAX_COMPETITORS", DefaultMaxCompetitors),
		JobChangeOnly:  envBool("CLAY_JOB_CHANGE_ONLY", false),
	}
	return opt
}

// ExportOptimized builds a tight Clay request (fewer titles/regions/queries)
// so launch uses minimal credits while still prioritizing job_change ≤150d.
func ExportOptimized(cfg *campaign.CampaignConfig, opt ExportOptions) (*ExportRequest, error) {
	if opt.MaxLeads <= 0 {
		opt.MaxLeads = DefaultMaxLeads
	}
	if opt.MaxTitles <= 0 {
		opt.MaxTitles = DefaultMaxTitles
	}
	if opt.MaxIndustries <= 0 {
		opt.MaxIndustries = DefaultMaxIndustries
	}
	if opt.MaxRegions <= 0 {
		opt.MaxRegions = DefaultMaxRegions
	}
	if opt.MaxCompetitors <= 0 {
		opt.MaxCompetitors = DefaultMaxCompetitors
	}

	// Clone + trim before Export so Validate still sees a complete ICP.
	slim := *cfg
	slim.IdealCustomer = cfg.IdealCustomer
	slim.IdealCustomer.Industries = capStrings(cfg.IdealCustomer.Industries, opt.MaxIndustries)
	// Keep industry_entries aligned with the trimmed industry labels.
	slim.IdealCustomer.IndustryEntries = capIndustryEntries(cfg.IdealCustomer.IndustryEntries, slim.IdealCustomer.Industries)
	slim.IdealCustomer.Countries = capStrings(cfg.IdealCustomer.Countries, opt.MaxRegions)
	// Prefer SMB/Mid only when many sizes - cheaper, tighter.
	if len(cfg.IdealCustomer.CompanySizes) > 2 {
		var kept []campaign.CompanySize
		for _, s := range cfg.IdealCustomer.CompanySizes {
			if s == campaign.CompanySizeSMB || s == campaign.CompanySizeMidMarket || s == campaign.CompanySizeStartup {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 {
			kept = cfg.IdealCustomer.CompanySizes[:2]
		}
		if len(kept) > 2 {
			kept = kept[:2]
		}
		slim.IdealCustomer.CompanySizes = kept
	}
	slim.DecisionMakerRoles = capStrings(cfg.DecisionMakerRoles, opt.MaxTitles)
	slim.CompetitorURLs = capStrings(cfg.CompetitorURLs, opt.MaxCompetitors)
	// Three product signals (job change + hiring + Matches your ICP).
	slim.BuyingSignals = []campaign.BuyingSignal{
		campaign.SignalJobChange,
		campaign.SignalHiring,
		campaign.SignalICPMatch,
	}

	req, err := Export(&slim)
	if err != nil {
		return nil, err
	}
	req.MaxLeads = opt.MaxLeads
	req.Optimized = true

	if opt.JobChangeOnly {
		var only []SignalQuery
		for _, q := range req.Queries {
			if q.SignalKind == signalstore.KindJobChange {
				only = append(only, q)
			}
		}
		if len(only) > 0 {
			req.Queries = only
		}
		req.PriorityOrder = []string{signalstore.KindJobChange}
	}
	return req, nil
}

// CapLeads trims a lead list to MaxLeads after priority sort.
func CapLeads(leads []PersonLead, max int) []PersonLead {
	if max <= 0 {
		max = DefaultMaxLeads
	}
	sorted := SortPersonLeads(leads)
	if len(sorted) <= max {
		return sorted
	}
	return sorted[:max]
}

func capStrings(in []string, n int) []string {
	if n <= 0 || len(in) <= n {
		return append([]string{}, in...)
	}
	return append([]string{}, in[:n]...)
}

// capIndustryEntries keeps entries whose industry label is still in the
// trimmed allowlist (order follows keep labels).
func capIndustryEntries(entries []campaign.IndustryEntry, keep []string) []campaign.IndustryEntry {
	if len(entries) == 0 {
		return nil
	}
	keepSet := make(map[string]bool, len(keep))
	for _, k := range keep {
		keepSet[strings.ToLower(strings.TrimSpace(k))] = true
	}
	var out []campaign.IndustryEntry
	for _, e := range entries {
		if keepSet[strings.ToLower(strings.TrimSpace(e.Industry))] {
			out = append(out, e)
		}
	}
	return out
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func envBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}
