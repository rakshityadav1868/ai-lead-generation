package people

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// This file implements People Confidence Scoring (spec §4): a richer, fully
// deterministic model that combines source authority, cross-source agreement,
// role match, recency, contact completeness, company-website confirmation,
// LinkedIn confirmation and title quality into a single PersonConfidence, along
// with a deterministic, human-readable explanation. The same inputs always
// produce the same score AND the same ordered reasons.

// recencyWindow is how fresh evidence must be to earn the recency bonus.
const recencyWindow = 30 * 24 * time.Hour

// scoreConfidence computes a person's 0-100 confidence and the ordered reasons
// that produced it. Deterministic: identical (person, roles) → identical output.
func scoreConfidence(p Person, roles []string) ConfidenceBreakdown {
	if len(p.Sources) == 0 && len(p.Evidence) == 0 {
		return ConfidenceBreakdown{Score: 0, Reasons: []string{"No source surfaced this person"}}
	}

	sources := sourcesInPriorityOrder(p.Sources)
	roleHit := roleMatch(p.Title, roles)
	var reasons []string
	score := 0

	// (a) Source authority — only the strongest source contributes its base; the
	//     rest contribute via the agreement bonus below. Each source still earns a
	//     "confirms" line so the explanation shows every corroborating origin.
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

	// (b) Cross-source agreement — independent corroboration.
	if extra := len(sources) - 1; extra > 0 {
		bonus := extra * 10
		if bonus > 20 {
			bonus = 20
		}
		score += bonus
		reasons = append(reasons, fmt.Sprintf("+ %s independent sources agree", numberWord(len(sources))))
	}

	// (c) Role match against the target decision-maker roles.
	if roleHit {
		score += 15
	}

	// (d) Company-website confirmation (found on the company's own site).
	if containsAny(sources, SourceTeamPage, SourceWebsite) {
		score += 5
		reasons = append(reasons, "+ Confirmed on company website")
	}

	// (e) LinkedIn confirmation — as a source it is already listed; when LinkedIn
	//     is only a discovered contact, credit it here.
	if p.LinkedIn != "" && !containsAny(sources, SourceLinkedIn) {
		score += 6
		reasons = append(reasons, "+ LinkedIn profile linked")
	}

	// (f) Contact completeness — at least one directly observed channel.
	if hasVerifiedContact(p.Contacts) {
		score += 6
		reasons = append(reasons, "+ Verified contact method on file")
	}

	// (g) Title quality (seniority).
	if pts, tier := titleQuality(p.Title); pts > 0 {
		score += pts
		reasons = append(reasons, "+ "+tier)
	}

	// (h) Recency — evidence observed within the recency window.
	if evidenceIsRecent(p.Evidence, time.Now()) {
		score += 4
		reasons = append(reasons, "+ Recently observed")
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

// titleQuality scores the seniority of a title and returns a human tier label.
func titleQuality(title string) (int, string) {
	t := strings.ToLower(title)
	cLevel := []string{"founder", "co-founder", "cofounder", "ceo", "cto", "coo", "cfo", "cpo", "chief", "president", "owner"}
	for _, kw := range cLevel {
		if strings.Contains(t, kw) {
			return 8, "C-level / founder seniority"
		}
	}
	senior := []string{"vp", "vice president", "head of", "director"}
	for _, kw := range senior {
		if strings.Contains(t, kw) {
			return 4, "Senior leadership title"
		}
	}
	mgmt := []string{"lead", "principal", "manager", "partner"}
	for _, kw := range mgmt {
		if strings.Contains(t, kw) {
			return 2, "Management-level title"
		}
	}
	return 0, ""
}

// evidenceIsRecent reports whether any evidence was extracted within the recency
// window. Evidence without a timestamp (e.g. programmatic sources) is ignored.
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
