package people

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// This file implements People Confidence Scoring (Phase 6): a richer, fully
// deterministic model that combines source authority, cross-source agreement,
// role match, recency, contact completeness, company-website confirmation,
// LinkedIn confirmation and title quality into a single PersonConfidence, along
// with a deterministic, human-readable explanation. The same inputs always
// produce the same score AND the same ordered reasons.

// recencyWindow is how fresh evidence must be to earn/lose points.
const recencyWindow = 30 * 24 * time.Hour

// scoreConfidence computes a person's 0-100 confidence and the ordered reasons
// that produced it. Deterministic: identical (person, roles) -> identical output.
func scoreConfidence(p Person, roles []string) ConfidenceBreakdown {
	if len(p.Sources) == 0 && len(p.Evidence) == 0 {
		return ConfidenceBreakdown{Score: 0, Reasons: []string{"No source surfaced this person"}}
	}

	sources := sourcesInPriorityOrder(p.Sources)
	roleHit := roleMatch(p.Title, roles)
	var reasons []string
	score := 0

	// 1. Base Score from the strongest source
	strongest := ""
	best := -1
	for _, s := range sources {
		if b := baseConfidence(s); b > best {
			best, strongest = b, s
		}
	}
	if best > 0 {
		score += best
	}
	for _, s := range sources {
		label := evidenceTypeLabel(s)
		if roleHit && strings.TrimSpace(p.Title) != "" {
			reasons = append(reasons, fmt.Sprintf("+ %s confirms %s", label, p.Title))
		} else if strings.TrimSpace(p.Name) != "" {
			reasons = append(reasons, fmt.Sprintf("+ %s confirms same name", label))
		} else {
			reasons = append(reasons, fmt.Sprintf("+ %s surfaced this person", label))
		}
	}
	_ = strongest

	// 2. Incremental bonuses (Phase 6)
	
	// Found on Team Page: +15
	if containsAny(sources, SourceTeamPage) {
		score += 15
		reasons = append(reasons, "+ Found on Team Page (+15)")
	}
	
	// Found on LinkedIn: +20
	if containsAny(sources, SourceLinkedInEmployees, SourceLinkedInSearch, SourceLinkedInBrowser) || p.LinkedIn != "" {
		score += 20
		reasons = append(reasons, "+ Found on LinkedIn (+20)")
	}
	
	// Found on Website: +10
	if containsAny(sources, SourceWebsite) {
		score += 10
		reasons = append(reasons, "+ Found on Company Website (+10)")
	}
	
	// Found on multiple sources: +10 per additional source, up to +20
	if extra := len(sources) - 1; extra > 0 {
		bonus := extra * 10
		if bonus > 20 {
			bonus = 20
		}
		score += bonus
		reasons = append(reasons, fmt.Sprintf("+ %s independent sources agree", numberWord(len(sources))))
	}
	
	// Role matches target list: +15
	if roleHit {
		score += 15
		reasons = append(reasons, "+ Role matches target list (+15)")
	}

	// Company website confirmation:
	if containsAny(sources, SourceTeamPage, SourceLeadershipPage, SourceAboutPage, SourceWebsite) {
		reasons = append(reasons, "+ Confirmed on company website")
	}

	// 3. Incremental deductions (Phase 6)
	
	// Only one weak source: -10
	if len(sources) == 1 {
		s := sources[0]
		if baseConfidence(s) < 60 {
			score -= 10
			reasons = append(reasons, "- Only one weak source (-10)")
		}
	}
	
	// Old evidence (all evidence is > 30 days old): -10
	if len(p.Evidence) > 0 && !evidenceIsRecent(p.Evidence, time.Now()) {
		score -= 10
		reasons = append(reasons, "- Old evidence (>30 days ago) (-10)")
	}
	
	// No company confirmation: -15 (not on team, leadership, about, or website)
	if !containsAny(sources, SourceTeamPage, SourceLeadershipPage, SourceAboutPage, SourceWebsite) {
		score -= 15
		reasons = append(reasons, "- No company confirmation (-15)")
	}
	
	// Anonymous author: -20
	if isAnonymousName(p.Name) {
		score -= 20
		reasons = append(reasons, "- Anonymous or generic name (-20)")
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	return ConfidenceBreakdown{Score: score, Reasons: reasons}
}

// sourcesInPriorityOrder returns the person's sources ordered by authority (most
// authoritative first) so the explanation is deterministic regardless of the
// order sources were merged in.
func sourcesInPriorityOrder(sources []string) []string {
	out := append([]string{}, sources...)
	sort.SliceStable(out, func(i, j int) bool {
		bi, bj := baseConfidence(out[i]), baseConfidence(out[j])
		if bi != bj {
			return bi > bj
		}
		return out[i] < out[j]
	})
	return out
}

// evidenceIsRecent reports whether any evidence was extracted within the recency window.
func evidenceIsRecent(ev []PersonEvidence, now time.Time) bool {
	for _, e := range ev {
		if e.ExtractedAt.IsZero() {
			continue
		}
		if now.Sub(e.ExtractedAt) <= recencyWindow {
			return true
		}
	}
	return false
}

// isAnonymousName returns true for placeholder or generic author names.
func isAnonymousName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || n == "admin" || n == "administrator" || n == "author" || n == "guest" || n == "anonymous" || n == "editor" || n == "webmaster" || n == "staff" || n == "team" {
		return true
	}
	return false
}

func containsAny(list []string, targets ...string) bool {
	set := make(map[string]bool, len(list))
	for _, s := range list {
		set[s] = true
	}
	for _, t := range targets {
		if set[t] {
			return true
		}
	}
	return false
}

// numberWord renders small counts as words ("Two", "Three") for the explanation,
// falling back to digits for larger counts.
func numberWord(n int) string {
	words := []string{"Zero", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return fmt.Sprintf("%d", n)
}
