package signalstore

import (
	"strings"
	"unicode"
)

// SignalLabel returns a human-facing label for Contacts / Agent UI.
func SignalLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindCompetitorEngagement:
		// Short Contacts label; proof link is the LinkedIn post (signals.url).
		return "Just engaged with a LinkedIn post"
	case KindPainPost:
		// Buyer posted a problem in our space that we can solve (proof = post URL).
		return "Pain post — problem we can solve"
	case KindHiring:
		// Prefer post-backed hiring; label stays short for Contacts.
		return "Hiring post (we're hiring / open roles)"
	case KindJobChange:
		// Geo-scoped LinkedIn ~90d filter and/or join language / insight.
		return "Strategic window: job change under 150 days"
	case KindFunding:
		return "Funding / news signal"
	case KindICPMatch:
		// Strong title + company ICP fit (e.g. CRO at Cresta) — not a 90d claim.
		return "Matches your ICP"
	default:
		return "Intent signal"
	}
}

// IsCompetitorStaff is true when this person works *at* (or is branded as) the
// competitor — employees, social team, etc. are NOT warm leads.
func IsCompetitorStaff(personTitle, personCompany, personName, competitorTarget string) bool {
	return IsCompetitorStaffAny(personTitle, personCompany, personName, competitorTarget)
}

// IsCompetitorStaffAny is true if the person is staff of ANY listed competitor
// brand (Apollo, Factors.ai, etc.). Peer-product employees are not buyers.
func IsCompetitorStaffAny(personTitle, personCompany, personName string, competitorTargets ...string) bool {
	var tokens []string
	seen := map[string]struct{}{}
	add := func(raw string) {
		for _, tok := range competitorTokens(raw) {
			if _, ok := seen[tok]; ok {
				continue
			}
			seen[tok] = struct{}{}
			tokens = append(tokens, tok)
		}
	}
	for _, t := range competitorTargets {
		add(t)
	}
	// Always include common peer products in this category when any competitor
	// context is present (sales intelligence / buying-signal tools).
	if len(tokens) > 0 {
		for _, peer := range DefaultPeerCompetitorBrands() {
			add(peer)
		}
	}
	if len(tokens) == 0 {
		return false
	}
	blob := strings.ToLower(strings.Join([]string{
		personTitle, personCompany, personName,
	}, " "))
	if blob == "" {
		return false
	}
	// Normalize @ Apollo.io → @apollo.io for matching
	blobNorm := strings.ReplaceAll(blob, " @ ", "@")
	blobNorm = strings.ReplaceAll(blobNorm, " ", "")

	for _, tok := range tokens {
		if tok == "" || len(tok) < 2 {
			continue
		}
		// Title patterns: "at apollo", "@apollo", "@apollo.io", "apollo.io |"
		if strings.Contains(blob, " at "+tok) ||
			strings.Contains(blob, "@"+tok) ||
			strings.Contains(blob, " @"+tok) ||
			strings.Contains(blob, tok+".io") ||
			strings.Contains(blob, tok+".ai") ||
			strings.Contains(blob, tok+" |") ||
			strings.Contains(blob, "| "+tok) ||
			strings.Contains(blob, " @ "+tok) {
			return true
		}
		// Compact: @apollo.io, director@apollo, factors.ai
		if strings.Contains(blobNorm, "@"+tok) ||
			strings.Contains(blobNorm, tok+".io") ||
			strings.Contains(blobNorm, tok+".ai") {
			return true
		}
		co := strings.ToLower(strings.TrimSpace(personCompany))
		if co != "" && (co == tok || strings.Contains(co, tok) ||
			strings.Contains(co, tok+".io") || strings.Contains(co, tok+".ai") ||
			strings.HasPrefix(co, tok)) {
			return true
		}
		title := strings.ToLower(personTitle)
		if strings.HasSuffix(title, " at "+tok) ||
			strings.Contains(title, " at "+tok+" ") ||
			strings.Contains(title, "at "+tok+".") {
			return true
		}
	}
	return false
}

// DefaultPeerCompetitorBrands are sales-intelligence / buying-signal peers.
// Employees of these companies are not ICP buyers for the same category.
func DefaultPeerCompetitorBrands() []string {
	return []string{
		"apollo", "apolloio", "apollo.io",
		"factors", "factors.ai", "factorsai",
		"zoominfo", "clay", "clearbit", "6sense", "demandbase",
		"gong", "outreach", "salesloft", "seamless", "lusha",
		"cognism", "rocketreach", "hunter", "snov",
	}
}

func competitorTokens(raw string) []string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return nil
	}
	if i := strings.Index(raw, "/company/"); i >= 0 {
		rest := raw[i+len("/company/"):]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			rest = rest[:j]
		}
		raw = rest
	}
	raw = strings.Trim(raw, "/")
	// Strip domain if full URL left
	raw = strings.TrimPrefix(raw, "www.")
	if i := strings.Index(raw, "linkedin.com"); i >= 0 {
		// already handled company path
	}

	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '-' || r == '_' || r == ' ' || r == '+' || r == '.'
	})
	seen := map[string]struct{}{}
	var out []string
	var add func(string)
	add = func(s string) {
		s = strings.TrimSpace(strings.ToLower(s))
		if s == "" || len(s) < 2 {
			return
		}
		switch s {
		case "ai", "io", "inc", "llc", "the", "and", "co", "com", "www", "http", "https", "linkedin", "company":
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
		// apolloio → apollo
		if strings.HasSuffix(s, "io") && len(s) > 4 {
			add(s[:len(s)-2])
		}
	}
	add(raw)
	for _, p := range parts {
		add(p)
	}
	return out
}

// interestPhrases — comment must hit at least one to count as product interest.
var interestPhrases = []string{
	"interested", "interest", "how much", "pricing", "price", "cost",
	"demo", "trial", "book a", "book time", "let's talk", "lets talk",
	"reach out", "dm me", "send me", "how do i", "how does", "does this",
	"integrate", "integration", "salesforce", "hubspot", "crm",
	"buy", "purchase", "subscribe", "sign up", "signup", "get started",
	"looking for", "we need", "our team", "for our sales", "for my team",
	"worth it", "recommend", "switching from", "alternative to",
	"compare", "vs ", " versus ", "evaluating", "poc", "pilot",
	"can you", "do you offer", "is there a", "free plan", "enterprise",
}

var noiseComment = []string{
	"congrats", "congratulations", "great post", "great share", "love this",
	"awesome", "amazing", "well said", "so true", "this is gold", "fire",
	"let's go", "lets go", "proud of you", "inspiring", "keep going",
	"thanks for sharing", "thank you for sharing", "following", "agreed",
	"100%", "this!", "yes!", "nice!", "cool!",
}

// CommentShowsInterest scores whether a comment looks like product / buying interest.
//
// Balanced: still rejects empty + pure cheerleading, but accepts substantive
// comments (questions, multi-sentence, interest phrases) so Contacts is not empty
// when the comments API works.
func CommentShowsInterest(commentText string) bool {
	t := strings.TrimSpace(commentText)
	// API often omits comment text but still returns a real commenter — keep them
	// if they passed person-quality gates (staff filter runs separately).
	if t == "" {
		return true
	}
	if countLetters(t) < 4 {
		return false
	}
	low := strings.ToLower(t)
	for _, bad := range []string{"not interested", "unsubscribe", "stop messaging", "spam", "scam"} {
		if strings.Contains(low, bad) {
			return false
		}
	}
	// Short cheerleading only
	for _, n := range noiseComment {
		if strings.Contains(low, n) && countLetters(t) < 35 {
			// allow if also has interest language
			for _, p := range interestPhrases {
				if strings.Contains(low, p) {
					return true
				}
			}
			return false
		}
	}
	for _, p := range interestPhrases {
		if strings.Contains(low, p) {
			return true
		}
	}
	// Questions
	if strings.Contains(t, "?") && countLetters(t) >= 10 {
		return true
	}
	// Substantive comment (not just emoji/noise)
	if countLetters(t) >= 40 {
		return true
	}
	// Medium comments that aren't pure noise
	if countLetters(t) >= 18 {
		return true
	}
	return false
}

func countLetters(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

// ShouldPromoteToContacts decides if a matched signal becomes a Contact.
// All five intent kinds may promote once EvaluateBuyer passes (ICP + content + person quality).
func ShouldPromoteToContacts(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindCompetitorEngagement, KindPainPost, KindHiring, KindJobChange, KindFunding, KindICPMatch:
		return true
	default:
		return true
	}
}
