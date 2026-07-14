package signalstore

import (
	"strings"
)

// BuyerEval is the write-time decision for whether a finding is a real ICP buyer
// (not competitor staff, not UI junk, not a free-pass non-buyer).
type BuyerEval struct {
	Match   bool   // ICP-matched buyer eligible for contacts (when kind allows)
	Reason  string // human-readable why matched or rejected
	Promote bool   // Match && ShouldPromoteToContacts(kind)
}

// Evidence codes set by the poller from LinkedIn path/filter (not forged comments).
const (
	EvidenceLinkedInRecentlyChangedJobs = "linkedin_recently_changed_jobs"
	EvidenceLinkedInActivelyHiring      = "linkedin_actively_hiring"
)

// EvaluateBuyer is the single quality gate used by the watcher before promote.
// competitorTarget is the job TargetURL (and/or peer brands) for competitor filtering.
// evidence is optional poll-path provenance (see Evidence* constants).
func EvaluateBuyer(
	kind string,
	personName, personTitle, personCompany, linkedinURL, publicID string,
	snippet string,
	competitorTarget string,
	icp ICPCriteria,
	evidence ...string,
) BuyerEval {
	kind = strings.ToLower(strings.TrimSpace(kind))
	name := strings.TrimSpace(personName)
	title := strings.TrimSpace(personTitle)
	li := strings.TrimSpace(linkedinURL)

	// 1) Competitor / peer-product staff are never buyers (Apollo, Factors.ai, …).
	// Always enforce peer list for every signal kind so competitor company people
	// never land in Contacts (user requirement: quality + no competitor companies).
	seed := competitorTarget
	if seed == "" {
		seed = "apollo" // enables DefaultPeerCompetitorBrands merge
	}
	if IsCompetitorStaffAny(title, personCompany, name, seed) {
		return BuyerEval{Reason: "competitor/peer-product staff (not a buyer)"}
	}

	// 2) Hard block known peer employees (title may omit employer brand).
	if blocked, reason := IsBlockedPeerLeadURL(li); blocked {
		return BuyerEval{Reason: "blocked peer employee: " + reason}
	}

	// 3) Plausible human + /in/ profile.
	if !IsPlausibleWarmLead(name, title, li, publicID) {
		return BuyerEval{Reason: "not a plausible person profile (junk name or missing /in/ URL)"}
	}

	// 4) Kind-specific content / path heuristics (cheap, no LLM).
	// Never invent snippet text — path evidence is explicit when LinkedIn filters apply.
	switch kind {
	case KindJobChange:
		if !LooksLikeJobChange(snippet, title) && !hasEvidence(evidence, EvidenceLinkedInRecentlyChangedJobs) {
			return BuyerEval{Reason: "not a job-change signal (no role-change language or LinkedIn job-change filter)"}
		}
	case KindFunding:
		if !LooksLikeFunding(snippet, title) {
			return BuyerEval{Reason: "not a funding signal (snippet lacks funding language)"}
		}
	case KindHiring:
		// ICP title required below. Optional actively-hiring filter is extra signal only.
	case KindPainPost, KindCompetitorEngagement:
		// Interest already filtered at poll time for comments; no extra content gate.
	}

	// 5) ICP title/seniority rules — required for all five kinds when configured.
	hasICP := len(icp.Titles) > 0 || len(icp.Seniorities) > 0
	if !hasICP {
		return BuyerEval{Reason: "no ICP titles/seniorities configured — refuse free-pass"}
	}
	if title == "" {
		return BuyerEval{Reason: "empty title cannot match ICP"}
	}
	if IsLikelyNonBuyerTitle(title) {
		return BuyerEval{Reason: "title looks like non-buyer (agency/content/consultant noise)"}
	}
	if !MatchICP(title, personCompany, "", icp) {
		return BuyerEval{Reason: "title does not match ICP buyer roles"}
	}

	// 5b) Company must sit inside ICP industries (not just "VP Sales" at a bank/realty).
	// Uses job ICPIndustries when set; otherwise DefaultB2BICPIndustries.
	if ok, why := CompanyICPFit(title, personCompany, "", icp.Industries); !ok {
		return BuyerEval{Reason: why}
	}

	// 6) Promote policy per kind.
	if !ShouldPromoteToContacts(kind) {
		return BuyerEval{
			Match:  true,
			Reason: "ICP buyer match but kind is not promoted to contacts",
		}
	}
	hit := firstICPHit(title, icp)
	coWhy := "company ICP ok"
	if ok, why := CompanyICPFit(title, personCompany, "", icp.Industries); ok {
		coWhy = why
	}
	return BuyerEval{
		Match:   true,
		Promote: true,
		Reason:  "ICP buyer: " + hit + "; " + coWhy,
	}
}

func hasEvidence(evidence []string, code string) bool {
	for _, e := range evidence {
		if e == code {
			return true
		}
	}
	return false
}

func firstICPHit(title string, icp ICPCriteria) string {
	low := strings.ToLower(title)
	for _, t := range icp.Titles {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if titleContainsRule(low, strings.ToLower(t)) || titleTokensMatch(low, strings.ToLower(t)) {
			return t
		}
	}
	for _, s := range icp.Seniorities {
		for _, tok := range seniorityTokens(s) {
			if strings.Contains(low, tok) {
				return s + " (" + tok + ")"
			}
		}
	}
	return "title rules"
}

// LooksLikeJobChange detects real role-change language (not random feed posts).
func LooksLikeJobChange(snippet, title string) bool {
	blob := strings.ToLower(strings.TrimSpace(snippet + " " + title))
	if blob == "" {
		return false
	}
	needles := []string{
		"excited to join", "thrilled to join", "joined as", "joining as",
		"starting as", "started as", "new role", "new position",
		"i'm excited to announce", "i am excited to announce",
		"pleased to announce that i", "happy to share that i've joined",
		"happy to share that i have joined", "day one at", "first day at",
		"accepted a role", "accepted an offer", "next chapter as",
		"now the ", "now vp ", "now head of ", "now director of ",
		"appointed as", "promoted to",
	}
	for _, n := range needles {
		if strings.Contains(blob, n) {
			return true
		}
	}
	return false
}

// LooksLikeFunding detects funding / capital language in a post or snippet.
func LooksLikeFunding(snippet, title string) bool {
	blob := strings.ToLower(strings.TrimSpace(snippet + " " + title))
	if blob == "" {
		return false
	}
	needles := []string{
		"raised", "raises", "raising", "raise", "series a", "series b", "series c",
		"series ", "seed round", "seed funding", "funding", "funded", "closed our",
		"announcing our raise", "we raised", "we've raised", "we have raised",
		"million in funding", "million series", "led by", "backed by",
		"venture capital", "growth equity", "pre-seed", "preseed",
	}
	for _, n := range needles {
		if strings.Contains(blob, n) {
			return true
		}
	}
	return false
}
