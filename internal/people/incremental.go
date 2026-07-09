package people

import (
	"sort"
	"time"
)

// This file implements incremental people updates (spec §6). When a company that
// was discovered before is re-processed, the freshly-scraped people are merged
// with the previously-cached people instead of replacing them:
//
//   - a person found again keeps their stable ID + original CreatedAt, and takes
//     the fresh evidence/contacts/confidence (their UpdatedAt advances);
//   - a person seen before but NOT re-found this pass is carried over untouched
//     (already-confirmed people are never dropped);
//   - a newly-appearing person is inserted as a delta.
//
// The result: re-running a company never rebuilds it from scratch, never
// duplicates a person, and surfaces only what actually changed.

// mergeStats reports what an incremental merge did.
type mergeStats struct {
	Refreshed int // people re-found and updated
	Inserted  int // brand-new people (delta)
	Carried   int // previously-confirmed people not re-found this pass
}

// mergeCompanyPeople merges freshly-discovered people with the prior cached set
// for the same company. companyID scopes the person keys.
func mergeCompanyPeople(companyID string, prior, fresh []Person, now time.Time) ([]Person, mergeStats) {
	var stats mergeStats

	priorByKey := make(map[string]Person, len(prior))
	for _, p := range prior {
		priorByKey[personKey(p, companyID)] = p
	}

	out := make([]Person, 0, len(fresh)+len(prior))
	seen := make(map[string]bool, len(fresh))

	for _, f := range fresh {
		key := personKey(f, companyID)
		seen[key] = true
		if pr, ok := priorByKey[key]; ok {
			// Re-found: preserve identity/creation, keep fresh data, advance clock.
			if !pr.CreatedAt.IsZero() {
				f.CreatedAt = pr.CreatedAt
			}
			f.UpdatedAt = now
			stats.Refreshed++
		} else {
			stats.Inserted++ // delta
		}
		out = append(out, f)
	}

	// Carry over confirmed people that were not re-found this pass.
	for _, p := range prior {
		if !seen[personKey(p, companyID)] {
			out = append(out, p)
			stats.Carried++
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Confidence != out[j].Confidence {
			return out[i].Confidence > out[j].Confidence
		}
		return out[i].Name < out[j].Name
	})
	return out, stats
}
