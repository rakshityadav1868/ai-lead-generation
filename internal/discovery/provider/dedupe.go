package provider

import (
	"net/url"
	"regexp"
	"strings"
)

// This file is identity resolution + merge: the logic that guarantees the same
// company never appears twice and the same person is never surfaced twice, no
// matter how many providers independently returned them.

var wwwPrefix = regexp.MustCompile(`^www\.`)

// NormalizeDomain reduces a URL or host to a canonical registrable host:
// lowercased, scheme stripped, leading "www." removed, path/query dropped. This
// is the primary company identity key.
func NormalizeDomain(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		// Fall back to a best-effort strip if it wasn't a parseable URL.
		host := strings.TrimSpace(strings.ToLower(raw))
		host = strings.TrimPrefix(host, "http://")
		host = strings.TrimPrefix(host, "https://")
		host = strings.SplitN(host, "/", 2)[0]
		return wwwPrefix.ReplaceAllString(host, "")
	}
	return wwwPrefix.ReplaceAllString(u.Hostname(), "")
}

// canonicalLinkedIn normalizes a LinkedIn URL to a comparable key (lowercased,
// scheme/host-normalized, trailing slash + query removed).
func canonicalLinkedIn(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return ""
	}
	s = strings.SplitN(s, "?", 2)[0]
	s = strings.TrimSuffix(s, "/")
	if i := strings.Index(s, "linkedin.com/"); i >= 0 {
		s = "linkedin.com/" + s[i+len("linkedin.com/"):]
	}
	return s
}

// companyKey returns the strongest available identity key for a company:
// domain, else LinkedIn URL, else normalized name.
func companyKey(c Company) string {
	if d := NormalizeDomain(c.Domain); d != "" {
		return "d:" + d
	}
	if d := NormalizeDomain(c.Website); d != "" {
		return "d:" + d
	}
	if l := canonicalLinkedIn(c.LinkedInURL); l != "" {
		return "l:" + l
	}
	if n := normalizeName(c.Name); n != "" {
		return "n:" + n
	}
	return ""
}

// personKey returns the strongest available identity key for a person:
// LinkedIn URL, else email, else name+company-domain.
func personKey(p Person) string {
	if l := canonicalLinkedIn(p.LinkedInURL); l != "" {
		return "l:" + l
	}
	if e := strings.TrimSpace(strings.ToLower(p.Email)); e != "" {
		return "e:" + e
	}
	name := normalizeName(p.FullName)
	dom := NormalizeDomain(p.CompanyDomain)
	if name != "" {
		return "n:" + name + "@" + dom
	}
	return ""
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// normalizeName lowercases and strips punctuation + common company suffixes so
// "Acme, Inc." and "acme inc" collapse to the same key.
func normalizeName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonAlnum.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	for _, suffix := range []string{" inc", " llc", " ltd", " limited", " corp", " gmbh", " co", " company"} {
		s = strings.TrimSuffix(s, suffix)
	}
	return strings.Join(strings.Fields(s), " ")
}

// mergeCompanies collapses a slice of canonical companies (from many providers)
// into a deduplicated set. Identical companies are merged field-by-field
// (non-empty wins, sources unioned), their people are deduped together, and
// confidence rises with the number of agreeing sources.
func mergeCompanies(in []Company) []Company {
	order := make([]string, 0, len(in))
	byKey := make(map[string]*Company, len(in))
	anon := 0

	for _, c := range in {
		key := companyKey(c)
		if key == "" {
			// Unidentifiable company - keep it, but it can never merge.
			key = "_anon:" + strconvItoa(anon)
			anon++
		}
		if existing, ok := byKey[key]; ok {
			mergeCompanyInto(existing, c)
		} else {
			cc := c
			byKey[key] = &cc
			order = append(order, key)
		}
	}

	out := make([]Company, 0, len(order))
	for _, key := range order {
		c := byKey[key]
		c.People = mergePeople(c.People)
		c.Sources = dedupeStrings(c.Sources)
		c.Confidence = confidenceFromSources(c.Sources)
		out = append(out, *c)
	}
	return out
}

// mergeCompanyInto folds src into dst: non-empty scalar fields fill blanks,
// slices union, people accumulate (deduped later).
func mergeCompanyInto(dst *Company, src Company) {
	dst.Domain = firstNonEmpty(dst.Domain, src.Domain)
	dst.LinkedInURL = firstNonEmpty(dst.LinkedInURL, src.LinkedInURL)
	dst.Name = firstNonEmpty(dst.Name, src.Name)
	dst.Industry = firstNonEmpty(dst.Industry, src.Industry)
	dst.EmployeeSize = firstNonEmpty(dst.EmployeeSize, src.EmployeeSize)
	dst.Headquarters = firstNonEmpty(dst.Headquarters, src.Headquarters)
	dst.Location = firstNonEmpty(dst.Location, src.Location)
	dst.Founded = firstNonEmpty(dst.Founded, src.Founded)
	dst.Description = firstNonEmpty(dst.Description, src.Description)
	dst.Website = firstNonEmpty(dst.Website, src.Website)
	dst.People = append(dst.People, src.People...)
	dst.Signals = append(dst.Signals, src.Signals...)
	dst.Sources = append(dst.Sources, src.Sources...)
}

// mergePeople deduplicates people within a company by personKey, unioning
// provenance and letting non-empty fields win.
func mergePeople(in []Person) []Person {
	order := make([]string, 0, len(in))
	byKey := make(map[string]*Person, len(in))
	anon := 0

	for _, p := range in {
		key := personKey(p)
		if key == "" {
			key = "_anon:" + strconvItoa(anon)
			anon++
		}
		if existing, ok := byKey[key]; ok {
			mergePersonInto(existing, p)
		} else {
			pp := p
			byKey[key] = &pp
			order = append(order, key)
		}
	}

	out := make([]Person, 0, len(order))
	for _, key := range order {
		p := byKey[key]
		p.Sources = dedupeStrings(p.Sources)
		p.Confidence = confidenceFromSources(p.Sources)
		out = append(out, *p)
	}
	return out
}

func mergePersonInto(dst *Person, src Person) {
	dst.LinkedInURL = firstNonEmpty(dst.LinkedInURL, src.LinkedInURL)
	dst.Email = firstNonEmpty(dst.Email, src.Email)
	dst.FullName = firstNonEmpty(dst.FullName, src.FullName)
	dst.Title = firstNonEmpty(dst.Title, src.Title)
	dst.Headline = firstNonEmpty(dst.Headline, src.Headline)
	dst.CompanyDomain = firstNonEmpty(dst.CompanyDomain, src.CompanyDomain)
	dst.CompanyName = firstNonEmpty(dst.CompanyName, src.CompanyName)
	dst.Location = firstNonEmpty(dst.Location, src.Location)
	dst.Seniority = firstNonEmpty(dst.Seniority, src.Seniority)
	dst.Phone = firstNonEmpty(dst.Phone, src.Phone)
	// A verified email status always beats inferred/unavailable.
	dst.EmailStatus = strongerEmailStatus(dst.EmailStatus, src.EmailStatus)
	dst.Signals = append(dst.Signals, src.Signals...)
	dst.Sources = append(dst.Sources, src.Sources...)
}

func strongerEmailStatus(a, b string) string {
	rank := map[string]int{"verified": 3, "inferred": 2, "unavailable": 1, "": 0}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// confidenceFromSources maps agreeing-source count to a 0..1 confidence: one
// source 0.6, two 0.8, three+ 0.95. Deterministic and explainable.
func confidenceFromSources(sources []string) float64 {
	switch n := len(dedupeStrings(sources)); {
	case n <= 0:
		return 0.5
	case n == 1:
		return 0.6
	case n == 2:
		return 0.8
	default:
		return 0.95
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// strconvItoa is a tiny local int→string to avoid importing strconv just for
// anonymous-key generation.
func strconvItoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}
