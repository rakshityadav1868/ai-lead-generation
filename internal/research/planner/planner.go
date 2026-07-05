// Package planner is the Research Planner: it decides WHAT to research for a
// company before anything is fetched. The engine never searches outside a
// planned task, so every company has the same bounded, predictable cost.
//
// The planner is fully deterministic — no LLM. Tasks derive from what the
// RuleSet requires and what the dossier does not yet cover.
package planner

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
)

// taskSpec is the static catalogue of search task types the planner can emit.
type taskSpec struct {
	taskType   research.TaskType
	objectives []research.Dimension
	queryFmt   string // %s = company name
	reason     string
}

var searchCatalogue = []taskSpec{
	{research.TaskSearchPricing, []research.Dimension{research.DimBusinessModel}, `"%s" pricing`, "verify business model and pricing surface"},
	{research.TaskSearchCustomers, []research.Dimension{research.DimIndustry, research.DimBusinessModel}, `"%s" customers case study`, "verify who they sell to"},
	{research.TaskSearchHiring, []research.Dimension{research.DimBuyingSignal, research.DimScale}, `"%s" careers hiring`, "hiring activity is a scale and buying signal"},
	{research.TaskSearchFunding, []research.Dimension{research.DimScale, research.DimBuyingSignal}, `"%s" funding raised`, "funding stage corroborates scale and momentum"},
	{research.TaskSearchFounder, []research.Dimension{research.DimIdentity, research.DimPain}, `"%s" founder CEO`, "founder presence verifies identity and surfaces pain"},
	{research.TaskSearchTech, []research.Dimension{research.DimTechnology}, `"%s" %s`, "verify ICP technologies in use"},
}

// Plan produces the initial task list for a company: always the website fetch
// (Tier-1 evidence first), then search tasks whose objectives are required by
// the RuleSet, capped at maxTasks.
func Plan(d research.CompanyDossier, rules *icprules.RuleSet, maxTasks int) []research.ResearchTask {
	var tasks []research.ResearchTask

	if d.Website != "" {
		tasks = append(tasks, research.ResearchTask{
			ID:         taskID(d.ID, string(research.TaskFetchWebsitePages), 0),
			Type:       research.TaskFetchWebsitePages,
			Objectives: []research.Dimension{research.DimIdentity, research.DimBusinessModel, research.DimTechnology, research.DimGeography, research.DimIndustry},
			URL:        d.Website,
			Reason:     "official website is the highest-quality (Tier 1) evidence source",
		})
	}

	required := requiredSet(rules)
	for i, spec := range searchCatalogue {
		if len(tasks) >= maxTasks {
			break
		}
		if !anyRequired(spec.objectives, required) {
			continue
		}
		query := buildQuery(spec, d, rules)
		if query == "" {
			continue
		}
		tasks = append(tasks, research.ResearchTask{
			ID:         taskID(d.ID, string(spec.taskType), i),
			Type:       spec.taskType,
			Objectives: spec.objectives,
			Query:      query,
			Reason:     spec.reason,
		})
	}
	return tasks
}

// PlanGaps produces the reflection round: targeted tasks ONLY for the
// dimensions that are still uncovered. A gap never rejects a company before
// one targeted retry has been attempted.
func PlanGaps(d research.CompanyDossier, rules *icprules.RuleSet, gaps []research.Dimension, maxTasks int) []research.ResearchTask {
	gapSet := make(map[research.Dimension]bool, len(gaps))
	for _, g := range gaps {
		gapSet[g] = true
	}
	var tasks []research.ResearchTask
	for i, spec := range searchCatalogue {
		if len(tasks) >= maxTasks {
			break
		}
		hits := false
		for _, obj := range spec.objectives {
			if gapSet[obj] {
				hits = true
				break
			}
		}
		if !hits {
			continue
		}
		query := buildQuery(spec, d, rules)
		if query == "" {
			continue
		}
		tasks = append(tasks, research.ResearchTask{
			ID:         taskID(d.ID, "gap_"+string(spec.taskType), i),
			Type:       spec.taskType,
			Objectives: spec.objectives,
			Query:      query,
			Reason:     "reflection: targeted retry for uncovered dimension",
		})
	}
	return tasks
}

func buildQuery(spec taskSpec, d research.CompanyDossier, rules *icprules.RuleSet) string {
	name := strings.TrimSpace(d.Name)
	if name == "" {
		return ""
	}
	if spec.taskType == research.TaskSearchTech {
		techs := topTechnologies(rules, 3)
		if len(techs) == 0 {
			return ""
		}
		return fmt.Sprintf(spec.queryFmt, name, strings.Join(techs, " "))
	}
	return fmt.Sprintf(spec.queryFmt, name)
}

func topTechnologies(rules *icprules.RuleSet, n int) []string {
	if rules == nil || len(rules.Technologies) == 0 {
		return nil
	}
	if len(rules.Technologies) < n {
		n = len(rules.Technologies)
	}
	return rules.Technologies[:n]
}

func requiredSet(rules *icprules.RuleSet) map[research.Dimension]bool {
	set := make(map[research.Dimension]bool)
	if rules == nil {
		return set
	}
	for _, d := range rules.RequiredDimensions {
		set[research.Dimension(d)] = true
	}
	return set
}

func anyRequired(objectives []research.Dimension, required map[research.Dimension]bool) bool {
	for _, obj := range objectives {
		if required[obj] {
			return true
		}
	}
	return false
}

func taskID(companyID, taskType string, idx int) string {
	return fmt.Sprintf("task_%s_%s_%d", companyID, taskType, idx)
}
