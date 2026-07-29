package companyclass

import (
	"context"
	"strings"
	"sync"
	"unicode/utf8"
)

// MinAboutRunes is the minimum usable About text for LLM classification /
// need-trigger qualification. Below this we treat the company as unverified
// (fail-closed — do not auto-pass).
const MinAboutRunes = 50

// MinAboutWords rejects very short token bags that are not prose.
const MinAboutWords = 6

// permanentAboutCache stores successful About text by company_id for the
// process lifetime. Source is ALWAYS Clay (search/enrichment) or a prior
// Clay-sourced row in company_registry.raw_description.
//
// Policy (final discovery rule):
//   - NO homepage scraping, NO headless Chrome, NO DuckDuckGo, NO LinkedIn reads.
//   - LinkedIn is outbound-only (invites/messages) elsewhere in the system.
//   - Empty Clay description → "unverified": fail-closed qualify, flag, don't hide.
var permanentAboutCache sync.Map // company_id → about string

// HasUsableAbout reports whether description is rich enough to classify buyers
// and evaluate need_triggers. Clay-provided About only.
func HasUsableAbout(desc string) bool {
	d := strings.TrimSpace(desc)
	if d == "" {
		return false
	}
	// Reject pure domain-ish fluff / URLs mistaken for About.
	low := strings.ToLower(d)
	if strings.HasPrefix(low, "http") && utf8.RuneCountInString(d) < 80 {
		return false
	}
	if looksLikeCSSOrJunkAbout(d) {
		return false
	}
	n := utf8.RuneCountInString(d)
	if n < MinAboutRunes {
		return false
	}
	if n < 80 && len(strings.Fields(d)) < MinAboutWords {
		return false
	}
	return true
}

// looksLikeCSSOrJunkAbout detects stylesheet / tracking-page text mistaken for About.
func looksLikeCSSOrJunkAbout(s string) bool {
	low := strings.ToLower(s)
	cssHits := 0
	for _, needle := range []string{
		"{", "}", ".hs-", "box-sizing", "margin:", "padding:",
		"@media", "font-family:", "text-decoration:", "a.cta_button",
		"-moz-box-sizing", "hs-breadcrumb", "hs-screen-reader",
	} {
		if strings.Contains(low, needle) {
			cssHits++
		}
	}
	return cssHits >= 2
}

// CachedAbout returns a permanently cached About for company_id, if any.
// Cache entries are Clay-sourced only (never scrape results).
func CachedAbout(companyID string) (string, bool) {
	id := strings.TrimSpace(companyID)
	if id == "" {
		return "", false
	}
	v, ok := permanentAboutCache.Load(id)
	if !ok {
		return "", false
	}
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if !HasUsableAbout(s) {
		return "", false
	}
	return s, true
}

// StoreCachedAbout permanently remembers a successful Clay About for company_id
// (process memory). Callers should also persist to company_registry.
func StoreCachedAbout(companyID, about string) {
	id := strings.TrimSpace(companyID)
	about = strings.TrimSpace(about)
	if id == "" || !HasUsableAbout(about) {
		return
	}
	permanentAboutCache.Store(id, about)
}

// SeedCachedAbouts bulk-loads About texts (e.g. from company_registry) into
// the process cache. Empty / unusable values are skipped.
func SeedCachedAbouts(m map[string]string) {
	for id, about := range m {
		StoreCachedAbout(id, about)
	}
}

// AcceptClayAbout upgrades in.Description only when Clay already provided
// usable text (or process cache has a Clay-sourced About). Never fetches
// the public web. Prefer this over EnrichAbout for new code.
func AcceptClayAbout(in *Input) {
	if in == nil {
		return
	}
	if HasUsableAbout(in.Description) {
		if in.CompanyID != "" {
			StoreCachedAbout(in.CompanyID, in.Description)
		}
		return
	}
	if in.CompanyID != "" {
		if cached, ok := CachedAbout(in.CompanyID); ok {
			in.Description = cached
		}
	}
}

// EnrichAbout is a Clay-only no-network helper kept for call-site compatibility.
// It never scrapes websites, LinkedIn, or search engines. It only:
//  1. accepts an already-present Clay description on in.Description
//  2. fills from permanent Clay-sourced process cache by company_id
//
// If Clay returned nothing → Description stays empty → fail-closed qualify
// treats the company as unverified (flag, don't hide).
func EnrichAbout(ctx context.Context, in *Input) {
	_ = ctx // reserved; no network I/O by design
	AcceptClayAbout(in)
}

// AboutSource labels where CompanyDescription came from (for discovery logs).
const (
	AboutSourceClay   = "clay"   // Clay FIND COMPANIES / people enrichment fields
	AboutSourceCache  = "cache"  // company_registry / process cache (Clay-sourced earlier)
	AboutSourceNone   = "none"   // unverified — fail-closed
)

// ClassifyAboutSource returns a stable label for funnel logging.
func ClassifyAboutSource(current, fromCache bool) string {
	if current {
		return AboutSourceClay
	}
	if fromCache {
		return AboutSourceCache
	}
	return AboutSourceNone
}
