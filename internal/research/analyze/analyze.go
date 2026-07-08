// Package analyze runs deterministic, pure scanners over gathered evidence
// and produces typed Findings. No I/O, no LLM — same inputs always yield the
// same findings.
package analyze

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
)

// Analyzer is a pure scanner producing findings from dossier + evidence.
type Analyzer interface {
	Name() string
	Analyze(d research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding
}

// DefaultAnalyzers returns the standard scanner set.
func DefaultAnalyzers() []Analyzer {
	return []Analyzer{
		pricingAnalyzer{},
		hiringAnalyzer{},
		fundingAnalyzer{},
		geographyAnalyzer{},
		scaleAnalyzer{},
		businessModelAnalyzer{},
		technologyAnalyzer{},
		customerAnalyzer{},
		identityAnalyzer{},
		stalenessAnalyzer{},
		industryAnalyzer{},
	}
}

// RunAll executes every analyzer in order.
func RunAll(analyzers []Analyzer, d research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	var findings []research.Finding
	for _, a := range analyzers {
		findings = append(findings, a.Analyze(d, rules, ev)...)
	}
	return findings
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func newFinding(analyzer string, dim research.Dimension, pol research.Polarity, statement string, evidenceIDs ...string) research.Finding {
	return research.Finding{
		ID:          fmt.Sprintf("f_%s_%s_%s", analyzer, dim, shortHash(statement)),
		Analyzer:    analyzer,
		Dimension:   dim,
		Polarity:    pol,
		Statement:   statement,
		EvidenceIDs: evidenceIDs,
	}
}

func shortHash(s string) string {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return fmt.Sprintf("%08x", h)
}

// evidenceMatching returns evidence whose text contains any keyword, along
// with the first keyword matched per record.
func evidenceMatching(ev []research.EvidenceRecord, keywords ...string) []research.EvidenceRecord {
	var out []research.EvidenceRecord
	for _, rec := range ev {
		text := strings.ToLower(rec.Title + " " + rec.Snippet + " " + rec.Markdown + " " + rec.URL)
		for _, kw := range keywords {
			if kw != "" && strings.Contains(text, strings.ToLower(kw)) {
				out = append(out, rec)
				break
			}
		}
	}
	return out
}

func ids(recs []research.EvidenceRecord) []string {
	out := make([]string, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.ID)
	}
	return out
}

// ─── analyzers ───────────────────────────────────────────────────────────────

type pricingAnalyzer struct{}

func (pricingAnalyzer) Name() string { return "pricing" }
func (a pricingAnalyzer) Analyze(_ research.CompanyDossier, _ *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	hits := evidenceMatching(ev, "/pricing", "pricing plan", "per month", "per seat", "free trial", "start free")
	if len(hits) == 0 {
		return nil
	}
	return []research.Finding{newFinding(a.Name(), research.DimBusinessModel, research.PolaritySupports,
		"Public pricing surface exists (self-serve/product business model indicator)", ids(hits)...)}
}

type hiringAnalyzer struct{}

func (hiringAnalyzer) Name() string { return "hiring" }
func (a hiringAnalyzer) Analyze(_ research.CompanyDossier, _ *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	hits := evidenceMatching(ev, "we're hiring", "we are hiring", "open positions", "open roles", "join our team", "/careers", "/jobs")
	if len(hits) == 0 {
		return nil
	}
	return []research.Finding{newFinding(a.Name(), research.DimBuyingSignal, research.PolaritySupports,
		"Active hiring detected", ids(hits)...)}
}

type fundingAnalyzer struct{}

func (fundingAnalyzer) Name() string { return "funding" }
func (a fundingAnalyzer) Analyze(_ research.CompanyDossier, _ *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	hits := evidenceMatching(ev, "raised $", "series a", "series b", "series c", "seed round", "seed funding", "funding round")
	if len(hits) == 0 {
		return nil
	}
	return []research.Finding{newFinding(a.Name(), research.DimScale, research.PolaritySupports,
		"Funding activity mentioned", ids(hits)...)}
}

type geographyAnalyzer struct{}

func (geographyAnalyzer) Name() string { return "geography" }
func (a geographyAnalyzer) Analyze(d research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	if rules == nil {
		return nil
	}
	var findings []research.Finding
	if hits := evidenceMatching(ev, rules.Geographies.Block...); len(hits) > 0 {
		findings = append(findings, newFinding(a.Name(), research.DimGeography, research.PolarityRefutes,
			"Evidence places the company in an excluded geography", ids(hits)...))
	}
	if len(rules.Geographies.Allow) > 0 {
		if hits := evidenceMatching(ev, rules.Geographies.Allow...); len(hits) > 0 {
			findings = append(findings, newFinding(a.Name(), research.DimGeography, research.PolaritySupports,
				"Evidence corroborates an ICP geography", ids(hits)...))
		}
		if d.Location != "" {
			if _, hit := icprules.MatchKeywords(d.Location, rules.Geographies.Allow); hit {
				findings = append(findings, newFinding(a.Name(), research.DimGeography, research.PolaritySupports,
					"Discovery metadata location matches ICP geography: "+d.Location))
			}
		}
	}
	return findings
}

type scaleAnalyzer struct{}

func (scaleAnalyzer) Name() string { return "scale" }
func (a scaleAnalyzer) Analyze(d research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	if rules == nil || len(rules.EmployeeRanges) == 0 {
		return nil
	}
	matches, known := rules.MatchesEmployeeRanges(d.EmployeeCount)
	if !known {
		return nil // unknown scale — stays uncovered, coverage gate handles it
	}
	if matches {
		return []research.Finding{newFinding(a.Name(), research.DimScale, research.PolaritySupports,
			"Employee count within ICP range: "+d.EmployeeCount)}
	}
	return []research.Finding{newFinding(a.Name(), research.DimScale, research.PolarityRefutes,
		"Employee count outside ICP range: "+d.EmployeeCount)}
}

type businessModelAnalyzer struct{}

func (businessModelAnalyzer) Name() string { return "business_model" }
func (a businessModelAnalyzer) Analyze(d research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	var findings []research.Finding
	if rules != nil {
		if hits := evidenceMatching(ev, rules.BusinessModels.Block...); len(hits) > 0 {
			findings = append(findings, newFinding(a.Name(), research.DimBusinessModel, research.PolarityRefutes,
				"Evidence indicates an excluded business model", ids(hits)...))
		}
		if len(rules.BusinessModels.Allow) > 0 {
			if hits := evidenceMatching(ev, rules.BusinessModels.Allow...); len(hits) > 0 {
				findings = append(findings, newFinding(a.Name(), research.DimBusinessModel, research.PolaritySupports,
					"Evidence corroborates ICP business model", ids(hits)...))
			}

			// Match against rich candidate metadata block
			text := strings.Join([]string{
				d.Name,
				d.CompanyType,
				d.Industry,
				d.About,
				d.Description,
				strings.Join(d.Specialities, " "),
			}, " ")
			if _, hit := icprules.MatchKeywords(text, rules.BusinessModels.Allow); hit {
				findings = append(findings, newFinding(a.Name(), research.DimBusinessModel, research.PolaritySupports,
					"Discovery metadata matches ICP business model constraints"))
			}
		}
	}
	agencyHits := evidenceMatching(filterTier1(ev), "our clients include", "portfolio of clients", "agency services", "full-service agency", "consulting services")
	if len(agencyHits) > 0 {
		findings = append(findings, newFinding(a.Name(), research.DimBusinessModel, research.PolarityRefutes,
			"Agency/consultancy language detected on official site", ids(agencyHits)...))
	}
	return findings
}

type industryAnalyzer struct{}

func (industryAnalyzer) Name() string { return "industry" }
func (a industryAnalyzer) Analyze(d research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	if rules == nil {
		return nil
	}
	var findings []research.Finding
	if hits := evidenceMatching(ev, rules.Industries.Block...); len(hits) > 0 {
		findings = append(findings, newFinding(a.Name(), research.DimIndustry, research.PolarityRefutes,
			"Evidence matches excluded industry keyword", ids(hits)...))
	}
	if len(rules.Industries.Allow) > 0 {
		if hits := evidenceMatching(ev, rules.Industries.Allow...); len(hits) > 0 {
			findings = append(findings, newFinding(a.Name(), research.DimIndustry, research.PolaritySupports,
				"Evidence corroborates ICP industry", ids(hits)...))
		}

		// Match against rich candidate metadata block
		text := strings.Join([]string{
			d.Name,
			d.CompanyType,
			d.Industry,
			d.About,
			d.Description,
			strings.Join(d.Specialities, " "),
		}, " ")
		if _, hit := icprules.MatchKeywords(text, rules.Industries.Allow); hit {
			findings = append(findings, newFinding(a.Name(), research.DimIndustry, research.PolaritySupports,
				"Discovery metadata matches ICP industry constraints"))
		}
	}
	return findings
}

type technologyAnalyzer struct{}

func (technologyAnalyzer) Name() string { return "technology" }
func (a technologyAnalyzer) Analyze(_ research.CompanyDossier, rules *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	if rules == nil || len(rules.Technologies) == 0 {
		return nil
	}
	var findings []research.Finding
	for _, tech := range rules.Technologies {
		if hits := evidenceMatching(ev, tech); len(hits) > 0 {
			findings = append(findings, newFinding(a.Name(), research.DimTechnology, research.PolaritySupports,
				"ICP technology mentioned: "+tech, ids(hits)...))
		}
	}
	return findings
}

type customerAnalyzer struct{}

func (customerAnalyzer) Name() string { return "customers" }
func (a customerAnalyzer) Analyze(_ research.CompanyDossier, _ *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	hits := evidenceMatching(ev, "case study", "case studies", "trusted by", "our customers", "customer stories", "testimonial")
	if len(hits) == 0 {
		return nil
	}
	return []research.Finding{newFinding(a.Name(), research.DimIndustry, research.PolaritySupports,
		"Customer evidence exists (case studies / logos / testimonials)", ids(hits)...)}
}

type identityAnalyzer struct{}

func (identityAnalyzer) Name() string { return "identity" }
func (a identityAnalyzer) Analyze(d research.CompanyDossier, _ *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	tier1 := filterTier1(ev)
	if len(tier1) == 0 {
		return nil
	}
	// Identity is corroborated when Tier-1 evidence mentions the company name.
	hits := evidenceMatching(tier1, d.Name)
	if len(hits) == 0 {
		hits = tier1[:1] // own-domain page fetched successfully still verifies existence
	}
	return []research.Finding{newFinding(a.Name(), research.DimIdentity, research.PolaritySupports,
		"Identity verified via Tier-1 sources", ids(hits)...)}
}

type stalenessAnalyzer struct{}

func (stalenessAnalyzer) Name() string { return "staleness" }
func (a stalenessAnalyzer) Analyze(_ research.CompanyDossier, _ *icprules.RuleSet, ev []research.EvidenceRecord) []research.Finding {
	hits := evidenceMatching(filterTier1(ev), "copyright 2019", "copyright 2020", "copyright 2021", "© 2019", "© 2020", "© 2021")
	if len(hits) == 0 {
		return nil
	}
	return []research.Finding{newFinding(a.Name(), research.DimIdentity, research.PolarityRefutes,
		"Official site appears stale (old copyright year)", ids(hits)...)}
}

func filterTier1(ev []research.EvidenceRecord) []research.EvidenceRecord {
	var out []research.EvidenceRecord
	for _, rec := range ev {
		if rec.Tier == research.Tier1 {
			out = append(out, rec)
		}
	}
	return out
}
