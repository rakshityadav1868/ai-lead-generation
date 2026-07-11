// Package providerbridge normalizes the pure canonical model produced by the
// provider layer into the internal types the existing discovery→pipeline flow
// already understands (merge.CandidateCompany, people.Person, DiscoveryBatch).
//
// This is the single seam where "where the data came from" is translated into
// "the shape the rest of the product speaks". It imports both the provider layer
// and the internal engines; nothing in discovery/ imports it, so there is no
// cycle. Swapping or adding providers never touches this file — it only ever
// sees the canonical model.
package providerbridge

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// Bridge holds one orchestration result and exposes it in the internal shapes:
//   - Batch()  → a DiscoveryBatch of deduplicated companies for the pipeline.
//   - People() → a PeopleDiscoverer that returns the provider-found people so the
//     pipeline surfaces them instead of scraping (qualification stays untouched).
//
// Companies and people share one identity key (companyID) so the pipeline's
// people lookup (keyed on CandidateCompany.LinkedInURL) resolves correctly.
type Bridge struct {
	companies []provider.Company
	// peopleByCompany maps the stamped companyID → converted internal people.
	peopleByCompany map[string][]people.Person
}

// NewBridge builds a bridge from a provider orchestration result.
func NewBridge(res provider.Result) *Bridge {
	b := &Bridge{
		companies:       res.Companies,
		peopleByCompany: make(map[string][]people.Person, len(res.Companies)),
	}
	for _, c := range res.Companies {
		id := companyID(c)
		b.peopleByCompany[id] = toInternalPeople(id, c)
	}
	return b
}

// companyID is the stable key stamped into CandidateCompany.LinkedInURL and used
// by the pipeline to match people back to their company. Real LinkedIn URL wins;
// otherwise a synthetic, deterministic key derived from domain/name is used so
// the company still has a stable identity through persistence.
func companyID(c provider.Company) string {
	if c.LinkedInURL != "" {
		return c.LinkedInURL
	}
	if d := provider.NormalizeDomain(firstNonEmpty(c.Domain, c.Website)); d != "" {
		return "provider://company/" + d
	}
	return "provider://company/" + slug(c.Name)
}

// Batch converts the deduplicated canonical companies into a single
// DiscoveryBatch. The whole pipeline downstream is unchanged — it cannot tell
// the batch came from Apollo/HarvestAPI rather than the browser crawler.
func (b *Bridge) Batch(plannerQuery string) discovery.DiscoveryBatch {
	cands := make([]discovery.DiscoveryCandidate, 0, len(b.companies))
	for _, c := range b.companies {
		cands = append(cands, discovery.DiscoveryCandidate{
			Company:      toCandidateCompany(c),
			PlannerQuery: plannerQuery,
		})
	}
	return discovery.DiscoveryBatch{
		BatchID:    "provider-" + time.Now().Format("20060102T150405.000"),
		Candidates: cands,
	}
}

// toCandidateCompany maps one canonical company into the internal merge type.
func toCandidateCompany(c provider.Company) merge.CandidateCompany {
	sources := c.Sources
	return merge.CandidateCompany{
		ID:               companyID(c),
		Name:             c.Name,
		LinkedInURL:      companyID(c), // identity key the pipeline matches on
		Website:          firstNonEmpty(c.Website, c.Domain),
		WebsiteDomain:    provider.NormalizeDomain(firstNonEmpty(c.Domain, c.Website)),
		Industry:         c.Industry,
		EmployeeCount:    c.EmployeeSize,
		Headquarters:     c.Headquarters,
		Location:         c.Location,
		Founded:          c.Founded,
		Description:      c.Description,
		About:            c.Description,
		DiscoverySources: sources,
		Signals:          signalLabels(c.Signals),
		Confidence:       int(c.Confidence * 100),
	}
}

func signalLabels(sigs []provider.Signal) []string {
	out := make([]string, 0, len(sigs))
	for _, s := range sigs {
		if s.Text != "" {
			out = append(out, string(s.Kind)+": "+s.Text)
		}
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
