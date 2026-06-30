package selector

import (
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/scorer"
)

var blacklistedDomains = map[string]bool{
	"google.com":          true,
	"ycombinator.com":     true,
	"crunchbase.com":      true,
	"github.com":          true,
	"producthunt.com":     true,
	"linkedin.com":        true,
	"twitter.com":         true,
	"x.com":               true,
	"facebook.com":        true,
	"medium.com":          true,
	"youtube.com":         true,
	"reddit.com":          true,
	"wikipedia.org":       true,
	"apipick.com":         true,
	"data4ai.com":         true,
	"thedatascientist.com": true,
}

var negativeKeywords = []string{
	"university", "school", "college", "portfolio", "consulting agency",
	"marketing agency", "web design agency", "government", "ministry",
	"department of", "temp agency", "freelance", "personal blog", "spam",
}

// Select filters and ranks scored candidates down to the top selected companies.
func Select(scored []scorer.ScoredCompany, profile planner.ResearchProfile, targetDomain string, minScore int, maxCompanies int) (selected []scorer.ScoredCompany, filteredCount int) {
	if maxCompanies <= 0 {
		maxCompanies = 100
	}

	targetDomain = strings.ToLower(strings.TrimPrefix(targetDomain, "www."))
	var candidates []scorer.ScoredCompany

	for _, c := range scored {
		// 1. Mandatory website presence
		if c.Website == "" {
			filteredCount++
			continue
		}

		// Clean website domain
		dom := cleanDomain(c.Website)

		// 2. Reject target domain (no-recrawl and no-self-discovery)
		if dom == targetDomain && targetDomain != "" {
			filteredCount++
			continue
		}

		// 3. Reject platform blacklisted domains
		if blacklistedDomains[dom] {
			filteredCount++
			continue
		}

		// 4. Reject negative keywords in name or description
		nameLower := strings.ToLower(c.Name)
		descLower := strings.ToLower(c.Description)
		isExcluded := false

		for _, kw := range negativeKeywords {
			if strings.Contains(nameLower, kw) || strings.Contains(descLower, kw) {
				isExcluded = true
				break
			}
		}

		// 5. Reject negative ICP indicators from GTM Planner Profile
		if !isExcluded {
			for _, neg := range profile.NegativeIndustries {
				if neg != "" && (strings.Contains(nameLower, strings.ToLower(neg)) || strings.Contains(descLower, strings.ToLower(neg))) {
					isExcluded = true
					break
				}
			}
			for _, negType := range profile.NegativeCompanyTypes {
				if negType != "" && (strings.Contains(nameLower, strings.ToLower(negType)) || strings.Contains(descLower, strings.ToLower(negType))) {
					isExcluded = true
					break
				}
			}
		}

		if isExcluded {
			filteredCount++
			continue
		}

		// 6. Enforce minimum score requirement
		if c.Score < minScore {
			filteredCount++
			continue
		}

		candidates = append(candidates, c)
	}

	// Sort by Score descending, then alphabetically by name to ensure stable sorting
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score == candidates[j].Score {
			return candidates[i].Name < candidates[j].Name
		}
		return candidates[i].Score > candidates[j].Score
	})

	// Select top N
	if len(candidates) > maxCompanies {
		filteredCount += (len(candidates) - maxCompanies)
		candidates = candidates[:maxCompanies]
	}

	return candidates, filteredCount
}

func cleanDomain(webURL string) string {
	s := strings.ToLower(webURL)
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	return s
}
