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
	// Filter was requested but geo was NOT applied - untrusted (cookie-local free-pass).
	EvidenceLinkedInRecentlyChangedJobs = "linkedin_recently_changed_jobs"
	EvidenceLinkedInActivelyHiring      = "linkedin_actively_hiring"
	// Filter + campaign geoUrn FACETED_SEARCH - shortlist only for job_change;
	// still require profile experience date OR join language for promote.
	EvidenceLinkedInRecentlyChangedJobsGeo = "linkedin_recently_changed_jobs_geo"
	EvidenceLinkedInActivelyHiringGeo      = "linkedin_actively_hiring_geo"
	// Profile experience: current role start date is within the strategic window
	// (default 150 days). Ground-truth verification - no post required.
	EvidenceProfileCurrentRoleRecent = "profile_current_role_recent"
)

// EvaluateBuyer is the single quality gate used by the watcher before promote.
// competitorTarget is the job TargetURL (and/or peer brands) for competitor filtering.
// sourceURL is the proof link (must be a real post for pain_post / competitor).
// evidence is optional poll-path provenance (see Evidence* constants).
func EvaluateBuyer(
	kind string,
	personName, personTitle, personCompany, linkedinURL, publicID string,
	snippet string,
	competitorTarget string,
	icp ICPCriteria,
	evidence ...string,
) BuyerEval {
	return EvaluateBuyerWithSource(kind, personName, personTitle, personCompany, linkedinURL, publicID, snippet, "", competitorTarget, "", icp, evidence...)
}

// EvaluateBuyerWithSource is EvaluateBuyer plus explicit source/proof URL checks
// and personLocation (LinkedIn secondarySubtitle / city line).
func EvaluateBuyerWithSource(
	kind string,
	personName, personTitle, personCompany, linkedinURL, publicID string,
	snippet, sourceURL string,
	competitorTarget string,
	personLocation string,
	icp ICPCriteria,
	evidence ...string,
) BuyerEval {
	kind = strings.ToLower(strings.TrimSpace(kind))
	name := strings.TrimSpace(personName)
	title := strings.TrimSpace(personTitle)
	li := strings.TrimSpace(linkedinURL)
	loc := strings.TrimSpace(personLocation)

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

	// 3b) Geography - never accept cookie-local India suggestions when ICP is US/UK/CA/AU.
	if ok, why := LocationICPFit(loc, title, personCompany, icp.Locations); !ok {
		return BuyerEval{Reason: why}
	}

	// 4) Kind-specific content / path heuristics (cheap, no LLM).
	// Never invent snippet text - path evidence is explicit when LinkedIn filters apply.
	switch kind {
	case KindICPMatch:
		// Title + company ICP gates below are enough. No date/post required.
		// Used when a strong ICP buyer was found but not inside the 90d window.
	case KindJobChange:
		// Accept when:
		//  1) profile current-role start within window, OR
		//  2) join/announce language or LinkedIn 90d insight text.
		// Search filter alone is not enough.
		if !LooksLikeVerifiedJobChange(snippet, title, evidence...) {
			return BuyerEval{Reason: "not a verified recent job-change (need profile start date within window, join language, or 90d insight)"}
		}
	case KindFunding:
		if !LooksLikeFunding(snippet, title) {
			return BuyerEval{Reason: "not a funding signal (snippet lacks funding language)"}
		}
	case KindHiring:
		// Require a real hiring POST as proof (not people-search "activelyHiring"
		// facet free-pass - that yields VP Sales faces with no post to open).
		if !LooksLikeLinkedInPostURL(sourceURL) {
			return BuyerEval{Reason: "hiring requires real LinkedIn post proof (openable feed/update or /posts/ URL)"}
		}
		if IsGarbageLinkedInChrome(snippet) {
			return BuyerEval{Reason: "hiring snippet is LinkedIn UI chrome, not post text"}
		}
		if !LooksLikeHiringContent(snippet, "") {
			// Title alone ("VP Sales") is not hiring proof - post body must say hiring.
			return BuyerEval{Reason: "post text is not a hiring signal (need we're hiring / open roles / join our team, etc.)"}
		}
	case KindPainPost:
		// Real post + post text about a problem we can solve (not random VP Sales).
		if !LooksLikeLinkedInPostURL(sourceURL) {
			return BuyerEval{Reason: "pain post requires real LinkedIn post proof (not profile/people search)"}
		}
		if !LooksLikePainContent(snippet, "") {
			return BuyerEval{Reason: "post text is not a problem/pain we can solve"}
		}
	case KindCompetitorEngagement:
		// Must be a real post they engaged on + comment shows product interest.
		if !LooksLikeLinkedInPostURL(sourceURL) {
			return BuyerEval{Reason: "competitor engagement requires real LinkedIn post proof"}
		}
		if !CommentShowsInterest(snippet) {
			return BuyerEval{Reason: "comment does not show product/buying interest"}
		}
	}

	// 5) ICP title/seniority rules - required for all five kinds when configured.
	hasICP := len(icp.Titles) > 0 || len(icp.Seniorities) > 0
	if !hasICP {
		return BuyerEval{Reason: "no ICP titles/seniorities configured - refuse free-pass"}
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

	// 5b) Real employer required + company must sit inside ICP industries.
	// Rejects self-employed / empty company (e.g. "VP Sales · Self-employed").
	if ok, why := HasRealEmployer(title, personCompany); !ok {
		return BuyerEval{Reason: why}
	}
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
	geoWhy := ""
	if ok, why := LocationICPFit(loc, title, personCompany, icp.Locations); ok {
		geoWhy = "; " + why
	}
	return BuyerEval{
		Match:   true,
		Promote: true,
		Reason:  "ICP buyer: " + hit + "; " + coWhy + geoWhy,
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

// HasEvidence is the exported form of hasEvidence for pollers.
func HasEvidence(evidence []string, code string) bool {
	return hasEvidence(evidence, code)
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

// LooksLikeLinkedInPostURL is true for feed/update, activity, ugcPost, /posts/.
func LooksLikeLinkedInPostURL(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return false
	}
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return false
	}
	return strings.Contains(s, "/feed/update/") ||
		strings.Contains(s, "activity:") ||
		strings.Contains(s, "ugcpost:") ||
		strings.Contains(s, "/posts/")
}

// LooksLikePainContent is true when post text describes a problem / buying pain
// that a B2B sales / outbound / lead-gen product could address - or clearly
// matches the search keyword that seeded the pain job.
//
// Definition (product): someone publicly posted a problem in our ICP space
// that we can solve - not "any VP Sales from people search".
func LooksLikePainContent(snippet, keyword string) bool {
	blob := strings.ToLower(strings.TrimSpace(snippet))
	if blob == "" {
		return false
	}
	// Reject pure job-title lines used as fake snippets.
	if len(blob) < 24 && (strings.Contains(blob, "vice president") ||
		strings.Contains(blob, "vp sales") || strings.HasPrefix(blob, "head of ")) {
		return false
	}
	// Keyword overlap (job target e.g. "sales prospecting tools").
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if kw != "" {
		hits := 0
		for _, tok := range strings.Fields(kw) {
			tok = strings.Trim(tok, ".,;:\"'")
			if len(tok) < 4 {
				continue
			}
			if strings.Contains(blob, tok) {
				hits++
			}
		}
		if hits >= 1 && len(blob) >= 20 {
			return true
		}
	}
	// Problem / intent language (buyer complaining or asking for help).
	needles := []string{
		"struggling", "struggle", "can't find", "cannot find", "cant find",
		"hard to find", "hard to get", "looking for", "anyone recommend",
		"any recommendations", "need better", "need a tool", "need tools",
		"tired of", "fed up", "broken", "pain point", "biggest challenge",
		"how do you", "how are you", "what tools", "which tool",
		"lead gen", "lead generation", "prospecting", "outbound",
		"pipeline", "qualification", "qualify leads", "icp",
		"sales automation", "sales tools", "outreach", "cold email",
		"not working", "isn't working", "doesnt work", "doesn't work",
		"manual process", "too manual", "waste time", "wasting time",
		"poor data", "bad data", "list building", "finding buyers",
	}
	for _, n := range needles {
		if strings.Contains(blob, n) {
			return true
		}
	}
	return false
}

// LooksLikeJobChange detects real role-change language (not random feed posts
// and not a static job title held for years).
func LooksLikeJobChange(snippet, title string) bool {
	blob := strings.ToLower(strings.TrimSpace(snippet + " " + title))
	if blob == "" {
		return false
	}
	// Reject false friends that are not "I just changed jobs".
	falseFriends := []string{
		"job change under 90", // our own forged label if it ever leaked into text
		"years of experience", "year of experience",
		"over 10 years", "over 5 years", "10+ years", "15+ years",
	}
	for _, f := range falseFriends {
		if strings.Contains(blob, f) && !hasJoinAnnouncePhrase(blob) {
			return false
		}
	}
	return hasJoinAnnouncePhrase(blob) || LooksLikeLinkedInJobChangeInsight(blob)
}

// hasJoinAnnouncePhrase is first-person / announcement language about a new role.
func hasJoinAnnouncePhrase(blob string) bool {
	needles := []string{
		"excited to join", "thrilled to join", "delighted to join", "honored to join",
		"joined as", "joining as", "joining the team", "joined the team",
		"starting as", "started as", "starting my new role", "started my new role",
		"new role as", "new position as", "new role at", "new position at",
		"i'm excited to announce", "i am excited to announce",
		"pleased to announce that i", "happy to share that i've joined",
		"happy to share that i have joined", "happy to share i've joined",
		"day one at", "first day at", "first week at",
		"accepted a role", "accepted an offer", "next chapter as", "next chapter at",
		"now the ", "now vp ", "now head of ", "now director of ", "now cro ",
		"appointed as", "promoted to", "i've joined", "i have joined",
		"just joined", "recently joined", "newly joined",
	}
	for _, n := range needles {
		if strings.Contains(blob, n) {
			return true
		}
	}
	return false
}

// LooksLikeLinkedInJobChangeInsight detects LinkedIn search-card insight text
// that explicitly states a recent job change (e.g. "Changed jobs in the past 90 days").
// Generic titles or city lines are NOT enough.
func LooksLikeLinkedInJobChangeInsight(text string) bool {
	blob := strings.ToLower(strings.TrimSpace(text))
	if blob == "" {
		return false
	}
	needles := []string{
		"changed jobs in the past 90 days",
		"changed jobs in the last 90 days",
		"changed jobs in the past 30 days",
		"changed jobs in the last 30 days",
		"changed jobs within the past",
		"changed jobs within the last",
		"recently changed jobs",
		"job change in the past 90",
		"new position in the past 90",
		"started a new position in the past",
		"started a new position in the last",
	}
	for _, n := range needles {
		if strings.Contains(blob, n) {
			return true
		}
	}
	return false
}

// LooksLikeVerifiedJobChange is the hard gate for promoting KindJobChange.
//
// Trusted paths (posts are optional - most people never announce a job change):
//  1. Profile experience: current role start within window (preferred ground truth)
//  2. Join/announce language in a post or summary
//  3. LinkedIn card insight text ("Changed jobs in the past 90 days")
//
// Geo-scoped search filter alone is NOT enough (shortlist only) - verify profile
// dates or language so multi-year tenures never get the 90d label.
func LooksLikeVerifiedJobChange(snippet, title string, evidence ...string) bool {
	if hasEvidence(evidence, EvidenceProfileCurrentRoleRecent) {
		return true
	}
	if LooksLikeJobChange(snippet, title) {
		return true
	}
	if LooksLikeLinkedInJobChangeInsight(snippet) {
		return true
	}
	return false
}

// LooksLikeHiringContent detects real hiring language (posts or insights).
// A static "VP Sales" title is NOT hiring.
func LooksLikeHiringContent(snippet, title string) bool {
	blob := strings.ToLower(strings.TrimSpace(snippet + " " + title))
	if blob == "" {
		return false
	}
	// Title-only "Sales Hiring Manager" is a role name, not a signal.
	// Prefer snippet-side language; still allow clear insight phrases in blob.
	needles := []string{
		"we're hiring", "we are hiring", "now hiring", "actively hiring",
		"hiring for", "hiring a ", "hiring an ", "hiring our",
		"join our team", "join the team", "open role", "open roles",
		"open position", "open positions", "we're looking for",
		"we are looking for", "looking to hire", "looking for a ",
		"expanding the sales", "building out the", "growing the sales",
		"sales team is hiring", "gtm team is hiring", "come work with us",
		"apply now", "job opening", "job openings",
		// LinkedIn profile/search insight phrasing
		"is hiring", "hiring on linkedin",
	}
	for _, n := range needles {
		if strings.Contains(blob, n) {
			return true
		}
	}
	return LooksLikeLinkedInHiringInsight(blob)
}

// LooksLikeLinkedInHiringInsight detects LinkedIn card insight text for hiring.
func LooksLikeLinkedInHiringInsight(text string) bool {
	blob := strings.ToLower(strings.TrimSpace(text))
	if blob == "" {
		return false
	}
	needles := []string{
		"is hiring",
		"hiring on linkedin",
		"open to work", // not hiring - explicitly exclude below
		"recently posted a job",
		"posted a job",
		"has job openings",
	}
	for _, n := range needles {
		if n == "open to work" {
			continue // job-seeker, not hiring manager
		}
		if strings.Contains(blob, n) {
			return true
		}
	}
	return false
}

// LooksLikeVerifiedHiring is the hard gate for KindHiring (poller-side).
// Requires real hiring language in the post/snippet. Geo activelyHiring filter
// alone is NOT enough - users must be able to open a hiring post as proof.
func LooksLikeVerifiedHiring(snippet, title string, evidence ...string) bool {
	_ = evidence
	if IsGarbageLinkedInChrome(snippet) {
		return false
	}
	// Prefer snippet (post body). Do not let a static job title free-pass.
	if LooksLikeHiringContent(snippet, "") {
		return true
	}
	return false
}

// IsGarbageLinkedInChrome is true for Voyager deco/type noise mistaken for proof text
// (e.g. "6K followers | com.linkedin.voyager.dash.deco.search.SimpleInsight").
func IsGarbageLinkedInChrome(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return false
	}
	if strings.Contains(low, "com.linkedin.voyager") ||
		strings.Contains(low, "com.linkedin.voyager.dash") ||
		strings.Contains(low, "imageattribute") ||
		strings.Contains(low, "simpleinsight") ||
		strings.Contains(low, "entityresultviewmodel") {
		return true
	}
	// Pure follower chrome without hiring words.
	if strings.Contains(low, "followers") && !LooksLikeHiringContent(s, "") {
		// "6K followers | …" alone is not proof
		if !strings.Contains(low, "hiring") && !strings.Contains(low, "open role") &&
			!strings.Contains(low, "join our") && !strings.Contains(low, "job opening") {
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
