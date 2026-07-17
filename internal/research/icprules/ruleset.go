// Package icprules compiles the Planner-generated ICP into a deterministic
// RuleSet and provides pure matching helpers used by the gates.
//
// The RuleSet is a DERIVED artifact: the planner ICP is the single source of
// truth and is never modified. One LLM call per ICP hash performs the
// compilation; the result is cached on disk and reused across runs.
package icprules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// IntRange is an inclusive numeric range. Max==0 means open-ended.
type IntRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// AllowBlock is a keyword allow/block list. Matching is case-insensitive
// substring containment. An empty Allow list means "no allow constraint".
type AllowBlock struct {
	Allow []string `json:"allow"`
	Block []string `json:"block"`
}

// RuleSet is the deterministic, evaluable form of the ICP.
type RuleSet struct {
	ICPHash       string    `json:"icp_hash"`
	CompiledAt    time.Time `json:"compiled_at"`
	PromptVersion string    `json:"prompt_version"`
	Model         string    `json:"model"`

	EmployeeRanges []IntRange `json:"employee_ranges"`
	Geographies    AllowBlock `json:"geographies"`
	Industries     AllowBlock `json:"industries"`
	BusinessModels AllowBlock `json:"business_models"`

	Technologies     []string `json:"technologies"`
	FundingStages    []string `json:"funding_stages"`
	NegativeKeywords []string `json:"negative_keywords"`

	// RequiredDimensions must each have at least one evidence-backed finding
	// for a company to clear the coverage gate.
	RequiredDimensions []string `json:"required_dimensions"`
}

// ICPHashValue returns the hash of the ICP this rule set was compiled from.
// It satisfies research.RuleSetHandle.
func (rs *RuleSet) ICPHashValue() string { return rs.ICPHash }

// ICPHash computes a stable hash of the ICP-bearing planner structs. Any
// change to the ICP re-opens every research verdict.
func ICPHash(plan *ltypes.PlannerStrategy) string {
	payload := struct {
		B ltypes.BusinessUnderstanding `json:"b"`
		C ltypes.CustomerUnderstanding `json:"c"`
		D ltypes.DiscoveryDimensions   `json:"d"`
	}{plan.BusinessUnderstanding, plan.CustomerUnderstanding, plan.DiscoveryDimensions}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// CachePath returns the on-disk location of a compiled RuleSet.
func CachePath(stateDir, icpHash string) string {
	return filepath.Join(stateDir, "rulesets", icpHash+".json")
}

// LoadCached loads a previously compiled RuleSet for the given ICP hash.
func LoadCached(stateDir, icpHash string) (*RuleSet, error) {
	data, err := os.ReadFile(CachePath(stateDir, icpHash))
	if err != nil {
		return nil, err
	}
	var rs RuleSet
	if err := json.Unmarshal(data, &rs); err != nil {
		return nil, err
	}
	return &rs, nil
}

// Save persists a compiled RuleSet to the cache.
func (rs *RuleSet) Save(stateDir string) error {
	path := CachePath(stateDir, rs.ICPHash)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// ─── Pure matching helpers (used by gates) ──────────────────────────────────

var rangeRe = regexp.MustCompile(`([\d,]+)\s*[-–—to]+\s*([\d,]+)|([\d,]+)\s*\+`)

// ParseEmployeeRange extracts an inclusive employee range from free text such
// as "11-50 employees", "1,001-5,000", or "10,001+". ok is false when no
// number is present ("unknown").
func ParseEmployeeRange(s string) (r IntRange, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return IntRange{}, false
	}
	m := rangeRe.FindStringSubmatch(s)
	if m == nil {
		return IntRange{}, false
	}
	clean := func(v string) int {
		n, _ := strconv.Atoi(strings.ReplaceAll(v, ",", ""))
		return n
	}
	if m[3] != "" { // "N+" form: open-ended
		return IntRange{Min: clean(m[3]), Max: 0}, true
	}
	return IntRange{Min: clean(m[1]), Max: clean(m[2])}, true
}

// RangesOverlap reports whether two inclusive ranges overlap. Max==0 is open-ended.
func RangesOverlap(a, b IntRange) bool {
	aMax := a.Max
	if aMax == 0 {
		aMax = 1 << 30
	}
	bMax := b.Max
	if bMax == 0 {
		bMax = 1 << 30
	}
	return a.Min <= bMax && b.Min <= aMax
}

// EmployeeRangesFromMarketLabels maps ICP company size labels to RuleSet bands
// (same product ladder as campaign.ProductSizeBand).
// Fail reasons should use campaign.SizeFailReason — never internal denylists.
func EmployeeRangesFromMarketLabels(labels []string) []IntRange {
	var hasStartup, hasSMB, hasMid, hasEnt bool
	for _, s := range labels {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "startup":
			hasStartup = true
		case "smb", "small", "small business":
			hasSMB = true
		case "mid market", "mid-market", "midmarket", "mid":
			hasMid = true
		case "enterprise":
			hasEnt = true
		}
	}
	if !hasStartup && !hasSMB && !hasMid && !hasEnt {
		return nil
	}
	if hasMid && !hasSMB && !hasStartup && !hasEnt {
		return []IntRange{{Min: 250, Max: 500}}
	}
	if hasEnt && !hasSMB && !hasStartup && !hasMid {
		return []IntRange{{Min: 500, Max: 0}}
	}
	if hasEnt {
		lo := 1
		if hasMid && !hasSMB && !hasStartup {
			lo = 250
		}
		return []IntRange{{Min: lo, Max: 0}}
	}
	if (hasSMB || hasStartup) && !hasMid {
		if hasStartup && !hasSMB {
			return []IntRange{{Min: 1, Max: 50}}
		}
		return []IntRange{{Min: 1, Max: 250}}
	}
	return []IntRange{{Min: 1, Max: 500}}
}

// MatchesEmployeeRanges reports whether the parsed employee text overlaps any
// allowed range. known is false when the text is unparseable — the caller must
// treat unknown as "not evidence", never as a pass or a fail.
func (rs *RuleSet) MatchesEmployeeRanges(employeeText string) (matches, known bool) {
	if len(rs.EmployeeRanges) == 0 {
		return true, true // no constraint
	}
	parsed, ok := ParseEmployeeRange(employeeText)
	if !ok {
		return false, false
	}
	for _, allowed := range rs.EmployeeRanges {
		if RangesOverlap(parsed, allowed) {
			return true, true
		}
	}
	return false, true
}

// MatchKeywords reports which keyword (lowercased) is contained in the text.
func MatchKeywords(text string, keywords []string) (string, bool) {
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		kw = strings.ToLower(strings.TrimSpace(kw))
		if kw != "" && strings.Contains(lower, kw) {
			return kw, true
		}
	}
	return "", false
}

// Evaluate applies an AllowBlock to text.
// blocked: a block keyword matched. allowed: an allow keyword matched (or no
// allow constraint exists). known: the text was non-empty.
func (ab AllowBlock) Evaluate(text string) (blocked bool, blockedBy string, allowed bool, known bool) {
	if strings.TrimSpace(text) == "" {
		return false, "", len(ab.Allow) == 0, false
	}
	if kw, hit := MatchKeywords(text, ab.Block); hit {
		return true, kw, false, true
	}
	if len(ab.Allow) == 0 {
		return false, "", true, true
	}
	_, hit := MatchKeywords(text, ab.Allow)
	return false, "", hit, true
}
