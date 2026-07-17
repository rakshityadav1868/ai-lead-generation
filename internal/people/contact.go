package people

import (
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// This file implements Contact Discovery & Verification (spec §3): it finds a
// person's reachable channels (LinkedIn, email, GitHub, Twitter/X, personal
// website, company profile) on the page they were discovered on, normalizes each
// into a canonical form, deduplicates across sources, and tags every channel
// verified | inferred | unavailable. It is deterministic and makes NO LLM calls.
//
// Verified  = the channel was directly observed in a source (published on-page).
// Inferred  = the channel was pattern-derived (e.g. an email guessed from the
//             name + company domain) - never observed, so it scores lower.
// Unavailable = a channel we looked for but could neither observe nor infer.

var (
	emailRe    = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	linkedInRe = regexp.MustCompile(`(?i)https?://(?:[a-z0-9]+\.)?linkedin\.com/in/[a-z0-9\-_%]+`)
	githubRe   = regexp.MustCompile(`(?i)https?://(?:www\.)?github\.com/[a-z0-9][a-z0-9\-]*`)
	twitterRe  = regexp.MustCompile(`(?i)https?://(?:www\.)?(?:twitter\.com|x\.com)/[a-z0-9_]{1,15}`)
)

// contactConfidence maps a (type, status) to a deterministic base confidence.
// Verified channels outrank inferred ones; inference is always penalized (§3:
// "confidence should decrease when a contact is inferred").
func contactConfidence(t ContactType, status ContactStatus) int {
	if status == ContactInferred {
		switch t {
		case ContactEmail:
			return 40
		default:
			return 35
		}
	}
	switch t { // verified
	case ContactEmail:
		return 90
	case ContactLinkedIn:
		return 85
	case ContactGitHub, ContactTwitter:
		return 70
	case ContactPersonalWebsite:
		return 65
	case ContactCompanyProfile:
		return 60
	default:
		return 50
	}
}

// discoverContacts extracts the contact methods for one person from the page
// they were found on. Channels observed near the person's name are VERIFIED; an
// email is additionally INFERRED from the company domain when none was observed.
func discoverContacts(name string, page *gather.FetchedPage, companyWebsite, source string, now time.Time) []ContactMethod {
	if page == nil {
		return nil
	}
	block := personBlock(page.Markdown, name)

	var found []ContactMethod
	add := func(t ContactType, raw string, status ContactStatus) {
		v := normalizeContact(t, raw)
		if v == "" {
			return
		}
		found = append(found, ContactMethod{
			Type:       t,
			Value:      v,
			Status:     status,
			Confidence: contactConfidence(t, status),
			Sources:    []string{source},
		})
	}

	for _, m := range linkedInRe.FindAllString(block, -1) {
		add(ContactLinkedIn, m, ContactVerified)
	}
	for _, m := range githubRe.FindAllString(block, -1) {
		if isGitHubProfile(m) {
			add(ContactGitHub, m, ContactVerified)
		}
	}
	for _, m := range twitterRe.FindAllString(block, -1) {
		if isTwitterHandle(m) {
			add(ContactTwitter, m, ContactVerified)
		}
	}
	for _, m := range emailRe.FindAllString(block, -1) {
		add(ContactEmail, m, ContactVerified)
	}

	// The page the person was discovered on is their company profile.
	add(ContactCompanyProfile, page.URL, ContactVerified)

	deduped := dedupContacts(found)

	// Infer an email from the company domain when none was observed (§3).
	if !hasType(deduped, ContactEmail) {
		if guess := inferEmail(name, companyWebsite); guess != "" {
			deduped = append(deduped, ContactMethod{
				Type:       ContactEmail,
				Value:      guess,
				Status:     ContactInferred,
				Confidence: contactConfidence(ContactEmail, ContactInferred),
				Sources:    []string{source},
			})
		}
	}
	return deduped
}

// personBlock returns the text window around the person's name - the line
// containing their (first-name-anchored) mention plus the following few lines -
// so contacts are attributed to the right person on a multi-person team page.
// Falls back to the whole page when the name is not located (single-profile
// pages).
func personBlock(md, name string) string {
	lines := splitCleanLines(md)
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(name)))
	if len(fields) == 0 {
		return md
	}
	first, last := fields[0], fields[len(fields)-1]
	for i, line := range lines {
		ll := strings.ToLower(line)
		if strings.Contains(ll, first) && strings.Contains(ll, last) {
			end := i + 6 // person contact blocks span a few lines (name, title, links)
			if end > len(lines) {
				end = len(lines)
			}
			start := i
			if start > 0 {
				start-- // include the line above (often holds the profile link)
			}
			return strings.Join(lines[start:end], "\n")
		}
	}
	return md
}

// normalizeContact canonicalizes a raw contact value for its type, returning ""
// when the value is unusable.
func normalizeContact(t ContactType, raw string) string {
	raw = strings.TrimSpace(strings.Trim(raw, "<>()[]\"' ."))
	if raw == "" {
		return ""
	}
	switch t {
	case ContactEmail:
		e := strings.ToLower(raw)
		if !strings.Contains(e, "@") || strings.HasPrefix(e, "@") {
			return ""
		}
		return e
	case ContactLinkedIn, ContactGitHub, ContactTwitter, ContactPersonalWebsite, ContactCompanyProfile:
		return normalizeProfileURL(raw)
	default:
		return raw
	}
}

// normalizeProfileURL lowercases the host, strips www/query/fragment and the
// trailing slash, so the same profile from two sources collapses to one value.
func normalizeProfileURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(strings.TrimPrefix(u.Host, "www."))
	if host == "twitter.com" {
		host = "x.com" // canonicalize X
	}
	path := strings.TrimRight(u.Path, "/")
	return "https://" + host + path
}

// isGitHubProfile rejects org/repo-style GitHub URLs (github.com/org/repo) and
// well-known non-profile paths, keeping only github.com/<user>.
func isGitHubProfile(raw string) bool {
	n := normalizeProfileURL(raw)
	rest := strings.TrimPrefix(n, "https://github.com/")
	if rest == n || rest == "" || strings.Contains(rest, "/") {
		return false
	}
	switch strings.ToLower(rest) {
	case "features", "about", "pricing", "login", "join", "explore", "topics", "marketplace", "sponsors":
		return false
	}
	return true
}

// isTwitterHandle rejects reserved Twitter/X paths that are not user handles.
func isTwitterHandle(raw string) bool {
	n := normalizeProfileURL(raw)
	rest := strings.TrimPrefix(strings.TrimPrefix(n, "https://x.com/"), "https://twitter.com/")
	if rest == "" || strings.Contains(rest, "/") {
		return false
	}
	switch strings.ToLower(rest) {
	case "home", "share", "intent", "search", "hashtag", "i", "login", "signup":
		return false
	}
	return true
}

// inferEmail guesses a "first.last@domain" corporate address from the person's
// name and the company website's domain. Deterministic; always marked inferred.
func inferEmail(name, companyWebsite string) string {
	domain := emailDomain(companyWebsite)
	if domain == "" {
		return ""
	}
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(name)))
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return -1
		}, p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) < 2 {
		return ""
	}
	return clean[0] + "." + clean[len(clean)-1] + "@" + domain
}

// emailDomain resolves the bare registrable domain from a company website URL.
func emailDomain(website string) string {
	website = strings.TrimSpace(website)
	if website == "" {
		return ""
	}
	if !strings.HasPrefix(website, "http://") && !strings.HasPrefix(website, "https://") {
		website = "https://" + website
	}
	u, err := url.Parse(website)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

// dedupContacts collapses identical (type,value) contacts, keeping the strongest
// status/confidence and the union of sources.
func dedupContacts(in []ContactMethod) []ContactMethod {
	byKey := make(map[string]*ContactMethod)
	var order []string
	for _, c := range in {
		if c.Value == "" {
			continue
		}
		key := string(c.Type) + "|" + c.Value
		if ex, ok := byKey[key]; ok {
			ex.Sources = unionStrings(ex.Sources, c.Sources)
			// verified beats inferred; higher confidence wins.
			if c.Status == ContactVerified && ex.Status != ContactVerified {
				ex.Status = ContactVerified
			}
			if c.Confidence > ex.Confidence {
				ex.Confidence = c.Confidence
			}
			continue
		}
		cp := c
		byKey[key] = &cp
		order = append(order, key)
	}
	out := make([]ContactMethod, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	return out
}

// mergeContacts unions two contact lists (used when the same person is found by
// multiple sources), re-deduplicating with status/confidence promotion.
func mergeContacts(a, b []ContactMethod) []ContactMethod {
	return dedupContacts(append(append([]ContactMethod{}, a...), b...))
}

func hasType(cs []ContactMethod, t ContactType) bool {
	for _, c := range cs {
		if c.Type == t {
			return true
		}
	}
	return false
}

// hasVerifiedContact reports whether the person has at least one directly
// observed (non-inferred) channel - used by confidence scoring.
func hasVerifiedContact(cs []ContactMethod) bool {
	for _, c := range cs {
		if c.Status == ContactVerified {
			return true
		}
	}
	return false
}

// EnsureAllContactTypes guarantees that all 6 contact types exist in the slice.
// If any is missing, it is appended with status ContactUnavailable.
// If a type is missing but can be inferred or derived from identity fields
// (e.g. LinkedIn or CompanyProfile URL), it uses that.
func EnsureAllContactTypes(contacts []ContactMethod, name, website, linkedin string) []ContactMethod {
	types := []ContactType{
		ContactLinkedIn,
		ContactEmail,
		ContactGitHub,
		ContactTwitter,
		ContactPersonalWebsite,
		ContactCompanyProfile,
	}
	
	existing := make(map[ContactType]ContactMethod)
	for _, c := range contacts {
		existing[c.Type] = c
	}
	
	var out []ContactMethod
	for _, t := range types {
		if c, ok := existing[t]; ok {
			if c.Value != "" {
				out = append(out, c)
				continue
			}
		}
		
		status := ContactUnavailable
		val := ""
		conf := 0
		
		if t == ContactLinkedIn && linkedin != "" {
			val = normalizeContact(ContactLinkedIn, linkedin)
			if val != "" {
				status = ContactVerified
				conf = contactConfidence(ContactLinkedIn, ContactVerified)
			}
		} else if t == ContactCompanyProfile && website != "" {
			val = normalizeContact(ContactCompanyProfile, website)
			if val != "" {
				status = ContactVerified
				conf = contactConfidence(ContactCompanyProfile, ContactVerified)
			}
		}
		
		out = append(out, ContactMethod{
			Type:       t,
			Value:      val,
			Status:     status,
			Confidence: conf,
		})
	}
	return out
}
