package clay

import (
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// PersonLead is a person-level row from Clay (or Clay-shaped webhook/fixture).
// Company enrichment fields (from Clay) power the company-fit qualification gate
// (industry / size / HQ / description) — see QualifyLead.
type PersonLead struct {
	// SignalKind: job_change | hiring | icp_match (Matches your ICP).
	SignalKind    string `json:"signal_kind"`
	Name          string `json:"name"`
	Title         string `json:"title"`
	CompanyName   string `json:"company_name"`
	CompanyDomain string `json:"company_domain,omitempty"`
	LinkedInURL   string `json:"linkedin_url,omitempty"`
	Email         string `json:"email,omitempty"`
	Phone         string `json:"phone,omitempty"`
	SourceURL     string `json:"source_url,omitempty"`
	Snippet       string `json:"snippet,omitempty"`
	PhotoURL      string `json:"photo_url,omitempty"`
	ObservedAt    string `json:"observed_at,omitempty"` // RFC3339 optional

	// JobChangeDate is latest role start (YYYY-MM-DD) for signal_recency_match.
	JobChangeDate string `json:"job_change_date,omitempty"`

	// Company enrichment from Clay FIND COMPANIES / people firmographics only.
	// Scout never scrapes company websites or LinkedIn for these fields.
	CompanyIndustry      string `json:"company_industry,omitempty"`
	CompanyEmployeeCount int    `json:"company_employee_count,omitempty"`
	CompanySizeLabel     string `json:"company_size_label,omitempty"` // e.g. "51-200"
	CompanyHQCountry     string `json:"company_hq_country,omitempty"`
	CompanyDescription   string `json:"company_description,omitempty"` // Clay About; empty = unverified
	CompanyLinkedInURL   string `json:"company_linkedin_url,omitempty"`
}

// ContactEntry is one person_contacts row (linkedin / email / phone).
type ContactEntry struct {
	Type       string   `json:"type"`
	Value      string   `json:"value"`
	Status     string   `json:"status"`
	Confidence int      `json:"confidence"`
	Sources    []string `json:"sources"`
}

// NormalizeSignalKind maps aliases to store signal kinds.
func NormalizeSignalKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case signalstore.KindJobChange, "job change", "recent_job_change", "new_role":
		return signalstore.KindJobChange
	case signalstore.KindHiring, "actively_hiring", "hiring_signal", "hiring_post":
		return signalstore.KindHiring
	case signalstore.KindICPMatch, "matches_icp", "icp", "matches your icp":
		return signalstore.KindICPMatch
	case signalstore.KindCompetitorEngagement, "competitor", "competitor_reaction", "engagement":
		return signalstore.KindCompetitorEngagement
	case signalstore.KindFunding:
		return signalstore.KindFunding
	case signalstore.KindPainPost, "pain":
		return signalstore.KindPainPost
	default:
		return strings.ToLower(strings.TrimSpace(kind))
	}
}

// ToSignal maps a Clay person lead into a signalstore.Signal for the warm-lead path.
// ICPMatch is set true so UpsertWarmLeadFromSignal accepts the lead (Clay already filtered by ICP).
func ToSignal(campaignID string, p PersonLead) signalstore.Signal {
	kind := NormalizeSignalKind(p.SignalKind)
	if kind == "" {
		kind = signalstore.KindJobChange
	}
	obs := time.Now().UTC()
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(p.ObservedAt)); err == nil {
		obs = t
	}
	li := strings.TrimSpace(p.LinkedInURL)
	src := strings.TrimSpace(p.SourceURL)
	if src == "" {
		src = li
	}
	snip := strings.TrimSpace(p.Snippet)
	if snip == "" {
		snip = "Clay · " + signalstore.SignalLabel(kind)
	}
	return signalstore.Signal{
		CampaignID:         campaignID,
		SignalKind:         kind,
		PersonLinkedInURL:  li,
		PersonName:         strings.TrimSpace(p.Name),
		PersonTitle:        strings.TrimSpace(p.Title),
		CompanyDomain:      strings.TrimSpace(p.CompanyDomain),
		CompanyName:        strings.TrimSpace(p.CompanyName),
		CompanyLinkedInURL: strings.TrimSpace(p.CompanyLinkedInURL),
		CompanyDescription: strings.TrimSpace(p.CompanyDescription),
		CompanyIndustry:    strings.TrimSpace(p.CompanyIndustry),
		PhotoURL:           strings.TrimSpace(p.PhotoURL),
		SourceURL:          src,
		TextSnippet:        snip,
		ICPMatch:           true,
		ObservedAt:         obs,
		// Email is carried for store contact write (see store.UpsertWarmLeadFromSignal).
		Email:      strings.TrimSpace(p.Email),
		SourceTags: []string{"clay"},
	}
}

// ContactEntries builds person_contacts rows from a Clay lead (LinkedIn + email + optional phone).
// Empty email still yields LinkedIn when present (pending email enrichment later).
func ContactEntries(p PersonLead) []ContactEntry {
	var out []ContactEntry
	sources := []string{"clay"}
	if li := strings.TrimSpace(p.LinkedInURL); li != "" {
		out = append(out, ContactEntry{
			Type: "linkedin", Value: li, Status: "verified", Confidence: 90, Sources: sources,
		})
	}
	if em := strings.TrimSpace(p.Email); em != "" {
		out = append(out, ContactEntry{
			Type: "email", Value: em, Status: "enriched", Confidence: 80, Sources: sources,
		})
	}
	if ph := strings.TrimSpace(p.Phone); ph != "" {
		out = append(out, ContactEntry{
			Type: "phone", Value: ph, Status: "enriched", Confidence: 70, Sources: sources,
		})
	}
	return out
}

// SortPersonLeads orders leads by signal priority (job_change first), then name.
func SortPersonLeads(in []PersonLead) []PersonLead {
	out := make([]PersonLead, len(in))
	copy(out, in)
	for i := 1; i < len(out); i++ {
		j := i
		for j > 0 {
			a, b := out[j-1], out[j]
			pa := signalstore.Priority(NormalizeSignalKind(a.SignalKind))
			pb := signalstore.Priority(NormalizeSignalKind(b.SignalKind))
			if pa < pb || (pa == pb && strings.ToLower(a.Name) <= strings.ToLower(b.Name)) {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
			j--
		}
	}
	return out
}

// WarmLeadConfidence is a kind-only baseline (tests / ranking). Real Contacts
// fire scores use store.ScoreWarmLead with title + proof.
func WarmLeadConfidence(kind string) int {
	switch NormalizeSignalKind(kind) {
	case signalstore.KindJobChange:
		return 68
	case signalstore.KindHiring:
		return 58
	case signalstore.KindICPMatch:
		return 42
	case signalstore.KindCompetitorEngagement:
		return 52
	case signalstore.KindPainPost:
		return 52
	case signalstore.KindFunding:
		return 55
	default:
		return 45
	}
}
