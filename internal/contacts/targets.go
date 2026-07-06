package contacts

import (
	"strings"

	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// Targets is the deterministic buying-committee targeting compiled from the
// Planner ICP. The ICP is consumed strictly read-only.
type Targets struct {
	DecisionMakers []string
	Champions      []string
	EndUsers       []string
}

// defaultDecisionMakers is the PRD Volume 3 target list, used when the ICP
// does not name decision makers explicitly.
var defaultDecisionMakers = []string{
	"founder", "co-founder", "ceo", "cro", "cmo",
	"vp marketing", "vp sales", "head of growth", "head of marketing",
	"revops", "revenue operations", "product marketing",
}

// CompileTargets derives targeting terms from the planner's customer
// understanding. Free-text ICP fields are split deterministically; the PRD
// default list backstops empty ICPs.
func CompileTargets(plan *ltypes.PlannerStrategy) Targets {
	t := Targets{}
	if plan != nil {
		t.DecisionMakers = splitRoleList(plan.CustomerUnderstanding.DecisionMakers)
		t.DecisionMakers = append(t.DecisionMakers, splitRoleList(plan.CustomerUnderstanding.BuyingCommittee)...)
		t.Champions = splitRoleList(plan.CustomerUnderstanding.Champions)
		t.EndUsers = splitRoleList(plan.CustomerUnderstanding.EndUsers)
	}
	if len(t.DecisionMakers) == 0 {
		t.DecisionMakers = defaultDecisionMakers
	}
	return t
}

// splitRoleList breaks a free-text role enumeration ("CEO, CMO; VP Marketing
// and Heads of Growth") into lowercase match terms.
func splitRoleList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	replacer := strings.NewReplacer(";", ",", "/", ",", " and ", ",", " or ", ",", "&", ",")
	parts := strings.Split(replacer.Replace(strings.ToLower(s)), ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || len(p) < 2 {
			continue
		}
		out = append(out, p)
	}
	return out
}

// MapInfluence classifies a role title against the compiled targets. Decision
// makers win over champions; unmatched senior titles fall back to the PRD
// default list; everything else is an influencer.
func MapInfluence(role string, t Targets) BuyingInfluence {
	r := strings.ToLower(role)
	if matchesAny(r, t.DecisionMakers) {
		return InfluenceDecisionMaker
	}
	if matchesAny(r, t.Champions) {
		return InfluenceChampion
	}
	if matchesAny(r, t.EndUsers) {
		return InfluenceEndUser
	}
	if matchesAny(r, defaultDecisionMakers) {
		return InfluenceDecisionMaker
	}
	return InfluenceInfluencer
}

// matchesAny reports whether the role contains any term. ICP fields often
// enumerate roles in the plural ("Analytics Engineers"); the singular form is
// tried as well so plural terms still match individual titles.
func matchesAny(role string, terms []string) bool {
	for _, term := range terms {
		if term == "" {
			continue
		}
		if strings.Contains(role, term) {
			return true
		}
		if singular := strings.TrimSuffix(term, "s"); singular != term && strings.Contains(role, singular) {
			return true
		}
	}
	return false
}
