package quality

import (
	"sort"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

// ParseOutcome records the result of parsing one collected page - success or a
// typed rejection code. It lets the parser report quantify success rate and
// invalid-page reasons without coupling to the parser package.
type ParseOutcome struct {
	URL     string
	OK      bool
	ErrCode string // ParseErrorCode when !OK
}

// ParserReport summarizes parsing quality (spec §13 Parser Report).
type ParserReport struct {
	PagesParsed     int            `json:"pages_parsed"`
	Succeeded       int            `json:"succeeded"`
	Failed          int            `json:"failed"`
	SuccessRate     float64        `json:"success_rate"`
	FailureByCode   map[string]int `json:"failure_by_code"`
	AvgCompleteness float64        `json:"avg_completeness"`
}

// FieldCoverage is the fraction (0-1) of accepted candidates that have a field.
type MetadataReport struct {
	Candidates int                `json:"candidates"`
	Coverage   map[string]float64 `json:"coverage"`
	// CompletenessHistogram buckets candidates by completeness decile label.
	CompletenessHistogram map[string]int `json:"completeness_histogram"`
}

// SignalReport summarizes evidence-backed signal quality.
type SignalReport struct {
	TotalSignals      int     `json:"total_signals"`
	EvidenceBacked    int     `json:"evidence_backed"`
	EvidenceBackedPct float64 `json:"evidence_backed_pct"`
	AvgConfidence     float64 `json:"avg_confidence"`
}

// GraphQualityReport summarizes the pre-graph validation outcome.
type GraphQualityReport struct {
	TotalCandidates       int            `json:"total_candidates"`
	Accepted              int            `json:"accepted"`
	Rejected              int            `json:"rejected"`
	RejectionByReason     map[string]int `json:"rejection_by_reason"`
	DuplicateURLs         int            `json:"duplicate_linkedin_urls"`
	DuplicateNames        int            `json:"duplicate_canonical_names"`
	DuplicateWebsites     int            `json:"duplicate_websites"`
	CompletenessHistogram map[string]int `json:"completeness_histogram"`
}

// DiscoveryReport bundles all validation reports into one artifact for the
// Research handoff and operator inspection.
type DiscoveryReport struct {
	Parser   ParserReport       `json:"parser"`
	Metadata MetadataReport     `json:"metadata"`
	Signals  SignalReport       `json:"signals"`
	Graph    GraphQualityReport `json:"graph_quality"`
}

// BuildParserReport computes parser-stage quality from per-page outcomes and
// the accepted candidates' completeness.
func BuildParserReport(outcomes []ParseOutcome, accepted []merge.CandidateCompany) ParserReport {
	r := ParserReport{PagesParsed: len(outcomes), FailureByCode: map[string]int{}}
	for _, o := range outcomes {
		if o.OK {
			r.Succeeded++
		} else {
			r.Failed++
			code := o.ErrCode
			if code == "" {
				code = "unknown"
			}
			r.FailureByCode[code]++
		}
	}
	if r.PagesParsed > 0 {
		r.SuccessRate = round2(float64(r.Succeeded) / float64(r.PagesParsed))
	}
	if len(accepted) > 0 {
		sum := 0
		for _, c := range accepted {
			s, _ := Completeness(c)
			sum += s
		}
		r.AvgCompleteness = round2(float64(sum) / float64(len(accepted)))
	}
	return r
}

// metadataFieldNames are the coverage dimensions reported (spec §13 Metadata).
var metadataFieldNames = []string{
	"name", "description", "industry", "employees", "website",
	"followers", "headquarters", "specialities",
}

func fieldPresent(c merge.CandidateCompany, field string) bool {
	switch field {
	case "name":
		return nonEmpty(c.Name)
	case "description":
		return nonEmpty(c.Description) || nonEmpty(c.About)
	case "industry":
		return nonEmpty(c.Industry)
	case "employees":
		return nonEmpty(c.EmployeeCount)
	case "website":
		return nonEmpty(c.Website)
	case "followers":
		return nonEmpty(c.Followers)
	case "headquarters":
		return nonEmpty(c.Headquarters) || nonEmpty(c.Location)
	case "specialities":
		return len(c.Specialities) > 0
	}
	return false
}

// BuildMetadataReport computes per-field coverage and a completeness histogram.
func BuildMetadataReport(accepted []merge.CandidateCompany) MetadataReport {
	r := MetadataReport{Candidates: len(accepted), Coverage: map[string]float64{}, CompletenessHistogram: histogram(accepted)}
	if len(accepted) == 0 {
		for _, f := range metadataFieldNames {
			r.Coverage[f] = 0
		}
		return r
	}
	for _, f := range metadataFieldNames {
		n := 0
		for _, c := range accepted {
			if fieldPresent(c, f) {
				n++
			}
		}
		r.Coverage[f] = round2(float64(n) / float64(len(accepted)))
	}
	return r
}

// BuildSignalReport summarizes evidence-backed signal quality across candidates.
func BuildSignalReport(accepted []merge.CandidateCompany) SignalReport {
	r := SignalReport{}
	confSum, confN := 0, 0
	for _, c := range accepted {
		r.TotalSignals += len(c.Signals)
		// A signal is evidence-backed when the candidate carries at least one
		// evidence item; per-signal evidence IDs live in the evidence graph.
		backed := len(c.Evidence) + len(c.Evidences)
		if backed > 0 {
			r.EvidenceBacked += len(c.Signals)
		}
		for _, e := range c.Evidence {
			confSum += e.Confidence
			confN++
		}
		for _, e := range c.Evidences {
			confSum += e.Confidence
			confN++
		}
	}
	if r.TotalSignals > 0 {
		r.EvidenceBackedPct = round2(float64(r.EvidenceBacked) / float64(r.TotalSignals))
	}
	if confN > 0 {
		r.AvgConfidence = round2(float64(confSum) / float64(confN))
	}
	return r
}

// BuildGraphQualityReport summarizes the validation outcome.
func BuildGraphQualityReport(total int, accepted []merge.CandidateCompany, rejected []RejectedCandidate) GraphQualityReport {
	r := GraphQualityReport{
		TotalCandidates:       total,
		Accepted:              len(accepted),
		Rejected:              len(rejected),
		RejectionByReason:     map[string]int{},
		CompletenessHistogram: histogram(accepted),
	}
	for _, rc := range rejected {
		r.RejectionByReason[string(rc.Reason)]++
		switch rc.Reason {
		case ReasonDuplicateURL:
			r.DuplicateURLs++
		case ReasonDuplicateName:
			r.DuplicateNames++
		case ReasonDuplicateWebsite:
			r.DuplicateWebsites++
		}
	}
	return r
}

// BuildReport assembles the full DiscoveryReport.
func BuildReport(outcomes []ParseOutcome, total int, accepted []merge.CandidateCompany, rejected []RejectedCandidate) DiscoveryReport {
	return DiscoveryReport{
		Parser:   BuildParserReport(outcomes, accepted),
		Metadata: BuildMetadataReport(accepted),
		Signals:  BuildSignalReport(accepted),
		Graph:    BuildGraphQualityReport(total, accepted, rejected),
	}
}

// histogram buckets candidates into completeness deciles (0-9,...,90-100).
func histogram(cands []merge.CandidateCompany) map[string]int {
	h := map[string]int{}
	buckets := []string{"0-19", "20-39", "40-59", "60-79", "80-100"}
	for _, b := range buckets {
		h[b] = 0
	}
	for _, c := range cands {
		s, _ := Completeness(c)
		switch {
		case s >= 80:
			h["80-100"]++
		case s >= 60:
			h["60-79"]++
		case s >= 40:
			h["40-59"]++
		case s >= 20:
			h["20-39"]++
		default:
			h["0-19"]++
		}
	}
	return h
}

// TopReasons returns the n most common rejection reasons, descending.
func TopReasons(byReason map[string]int, n int) []string {
	type kv struct {
		k string
		v int
	}
	var kvs []kv
	for k, v := range byReason {
		kvs = append(kvs, kv{k, v})
	}
	sort.Slice(kvs, func(i, j int) bool {
		if kvs[i].v != kvs[j].v {
			return kvs[i].v > kvs[j].v
		}
		return kvs[i].k < kvs[j].k
	})
	var out []string
	for i, x := range kvs {
		if i >= n {
			break
		}
		out = append(out, x.k+" ("+itoa(x.v)+")")
	}
	return out
}

func round2(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}
