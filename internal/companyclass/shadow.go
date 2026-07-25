package companyclass

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

// Registry is the persistence surface for company classification (implemented by store).
type Registry interface {
	GetClassifications(ctx context.Context, companyIDs []string) (map[string]Classification, error)
	UpsertCompanyRegistry(ctx context.Context, in Input) error
	UpsertCompanyClassification(ctx context.Context, c Classification) error
}

// ShadowStats reports what a shadow pass did (Phase 1: store only, never filter).
type ShadowStats struct {
	Seen       int // unique company ids in the batch
	CacheHits  int // fresh classifications reused
	Classified int // newly written classifications
	Failed     int // zero-confidence failure rows still stored
	Skipped    int // no resolvable id
}

// ShadowEnabled is true unless COMPANY_CLASSIFY_SHADOW is explicitly "0"/"false"/"off".
// Phase 1 defaults on when a provider is available.
func ShadowEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("COMPANY_CLASSIFY_SHADOW")))
	switch v {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

// InputsFromPersonLeads dedupes Clay leads into thin classification inputs.
func InputsFromPersonLeads(leads []leads.PersonLead) []Input {
	seen := map[string]bool{}
	var out []Input
	for _, l := range leads {
		in := InputFromPersonLead(l)
		if in.CompanyID == "" || seen[in.CompanyID] {
			continue
		}
		seen[in.CompanyID] = true
		out = append(out, in)
	}
	return out
}

// InputFromPersonLead maps one Clay person lead's company fields.
func InputFromPersonLead(l leads.PersonLead) Input {
	band := EmployeeBandFromCount(l.CompanyEmployeeCount)
	if band == "" {
		band = EmployeeBandFromLabel(l.CompanySizeLabel)
	}
	id := ResolveID(l.CompanyLinkedInURL, l.CompanyDomain, l.CompanyName)
	return Input{
		CompanyID:    id,
		Name:         strings.TrimSpace(l.CompanyName),
		Domain:       NormalizeDomain(l.CompanyDomain),
		SourceURL:    strings.TrimSpace(l.CompanyLinkedInURL),
		Description:  strings.TrimSpace(l.CompanyDescription),
		Industry:     strings.TrimSpace(l.CompanyIndustry),
		EmployeeBand: band,
		HQRegion:     strings.TrimSpace(l.CompanyHQCountry),
	}
}

// RunShadowClassifies missing/stale companies and stores results.
// Does not filter leads — Phase 1 shadow mode only.
func RunShadow(
	ctx context.Context,
	reg Registry,
	provider llm.Provider,
	inputs []Input,
	logger *slog.Logger,
) (ShadowStats, error) {
	var stats ShadowStats
	if reg == nil || provider == nil {
		return stats, fmt.Errorf("companyclass: shadow requires registry and provider")
	}
	if logger == nil {
		logger = slog.Default()
	}

	// Drop empty ids.
	var valid []Input
	for _, in := range inputs {
		if strings.TrimSpace(in.CompanyID) == "" {
			stats.Skipped++
			continue
		}
		valid = append(valid, in)
	}
	stats.Seen = len(valid)
	if len(valid) == 0 {
		return stats, nil
	}

	ids := make([]string, len(valid))
	for i, in := range valid {
		ids[i] = in.CompanyID
	}
	existing, err := reg.GetClassifications(ctx, ids)
	if err != nil {
		return stats, fmt.Errorf("companyclass: get classifications: %w", err)
	}

	staleAfter := DefaultStaleAfter
	now := time.Now().UTC()
	var needLLM []Input
	var noAbout []Input
	for i := range valid {
		in := valid[i]
		// Best-effort: fill/upgrade About from homepage when Clay left it
		// empty or only a thin og:description (EnrichAbout no-ops when rich).
		EnrichAbout(ctx, &in)
		valid[i] = in
		// Always refresh registry metadata (cheap upsert).
		if err := reg.UpsertCompanyRegistry(ctx, in); err != nil {
			logger.Warn("companyclass registry upsert failed", "company_id", in.CompanyID, "err", err)
		}
		cl, ok := existing[in.CompanyID]
		// Re-run when prior row was a domain-guess / missing-about placeholder,
		// even if still "fresh" by time — we may now have real About text.
		if ok && IsFresh(cl, now, staleAfter) && !shouldReclassify(cl, in) {
			// Cheap refine: fix product_category / buyer industries from About
			// without another LLM call (e.g. Vector marketers ≠ software_tech).
			if HasUsableAbout(in.Description) {
				refined := applyThinInput(in, cl)
				if refined.ProductCategory != cl.ProductCategory ||
					refined.ProductCategoryConfidence != cl.ProductCategoryConfidence ||
					!sameStringSlice(refined.SellsToIndustry, cl.SellsToIndustry) {
					if err := reg.UpsertCompanyClassification(ctx, refined); err != nil {
						logger.Warn("companyclass refine upsert failed",
							"company_id", in.CompanyID, "err", err)
					} else {
						stats.Classified++
					}
				}
			}
			stats.CacheHits++
			continue
		}
		if !HasUsableAbout(in.Description) {
			// Never call LLM on domain/name alone — that produced "AI domain, likely B2B".
			noAbout = append(noAbout, in)
			continue
		}
		needLLM = append(needLLM, in)
	}

	// Store explicit "not classified" rows (confidence 0) — do not hide.
	for _, in := range noAbout {
		cl := NotClassifiedPlaceholder(in)
		if err := reg.UpsertCompanyClassification(ctx, cl); err != nil {
			logger.Warn("companyclass not-classified upsert failed",
				"company_id", in.CompanyID, "err", err)
			stats.Failed++
			continue
		}
		stats.Classified++
		stats.Failed++ // count as failed quality, not model crash
		logger.Info("companyclass skipped LLM — no about text",
			"company_id", in.CompanyID, "name", in.Name, "domain", in.Domain)
	}

	if len(needLLM) == 0 {
		logger.Info("companyclass shadow",
			"seen", stats.Seen, "cache_hits", stats.CacheHits,
			"classified", stats.Classified, "no_about", len(noAbout))
		return stats, nil
	}

	clf := &Classifier{Provider: provider, BatchSize: DefaultBatchSize}
	results, err := clf.ClassifyAll(ctx, needLLM)
	if err != nil {
		return stats, fmt.Errorf("companyclass: classify: %w", err)
	}

	for _, cl := range results {
		if cl.Confidence == 0 {
			stats.Failed++
		}
		if err := reg.UpsertCompanyClassification(ctx, cl); err != nil {
			logger.Warn("companyclass classification upsert failed",
				"company_id", cl.CompanyID, "err", err)
			stats.Failed++
			continue
		}
		stats.Classified++
	}

	logger.Info("companyclass shadow",
		"seen", stats.Seen,
		"cache_hits", stats.CacheHits,
		"classified", stats.Classified,
		"failed", stats.Failed,
		"skipped", stats.Skipped,
	)
	return stats, nil
}

// shouldReclassify is true when a cached row is junk (domain guess / no about)
// or when we now have usable About and the prior row had confidence < 0.5.
func shouldReclassify(cl Classification, in Input) bool {
	if looksLikeDomainGuess(cl.Reason) || cl.Reason == "missing company about text" {
		return true
	}
	if cl.Confidence < 0.5 && HasUsableAbout(in.Description) {
		return true
	}
	if cl.Confidence <= 0 {
		return true
	}
	return false
}

func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// MatchSummary aggregates Match results for UI-style breakdown (Phase 2+).
// Phase 1 may call this in logs only; never use it to drop leads yet.
type MatchSummary struct {
	Surfaced int
	Hidden   int
	Flagged  int
	ByRule   map[string]int
}

// SummarizeMatches runs Match for each classification against icp.
func SummarizeMatches(classes []Classification, icp ICPFilter) MatchSummary {
	s := MatchSummary{ByRule: map[string]int{}}
	for _, c := range classes {
		r := Match(c, icp)
		if r.Surface {
			s.Surfaced++
			if r.Flag {
				s.Flagged++
				if r.Rule != "" {
					s.ByRule[r.Rule]++
				}
			}
		} else {
			s.Hidden++
			if r.Rule != "" {
				s.ByRule[r.Rule]++
			}
		}
	}
	return s
}
