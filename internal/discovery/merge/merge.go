package merge

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type CandidateCompany struct {
	ID                  string
	Name                string
	LinkedInURL         string
	Website             string
	About               string
	Description         string
	Industry            string
	EmployeeCount       string
	Followers           string
	Headquarters        string
	Location            string
	Founded             string
	CompanyType         string
	Specialities        []string
	WebsiteDomain       string
	ProfileCompleteness string

	Posts            []parser.PostEntity
	Evidences        []graph.Evidence
	Signals          []string
	DiscoverySources []string // "LinkedIn Company Search", "LinkedIn Post Search"

	// Provenance / Audit fields
	DiscoveredFromQueries []string
	DiscoveryCount        int
	FirstSeen             string
	LastSeen              string
	SourceURLs            []string
	MatchedSignals        []string
}

func Merge(companies []CandidateCompany) []CandidateCompany {
	var resolved []CandidateCompany

	for _, c := range companies {
		// Initialize the stable internal key for the new candidate
		c.ID = ResolveStableID(c)
		if c.DiscoveryCount == 0 {
			c.DiscoveryCount = 1
		}
		if c.FirstSeen == "" {
			c.FirstSeen = time.Now().Format(time.RFC3339)
		}
		if c.LastSeen == "" {
			c.LastSeen = c.FirstSeen
		}
		if len(c.DiscoverySources) == 0 {
			c.DiscoverySources = []string{"LinkedIn Company Search"}
		}

		foundIdx := -1
		bestConfidence := 0
		var bestMatchedSignals []string

		var collisionCandidate string
		var collisionReason string

		for idx, r := range resolved {
			conf, matchedSignals, mismatchReason := CalculateConfidence(c, r)

			// Clean names to check for potential name collisions
			isPotentialCollision := NormalizeName(c.Name) == NormalizeName(r.Name)

			if mismatchReason != "" {
				if isPotentialCollision {
					collisionCandidate = r.Name
					collisionReason = mismatchReason
				}
				continue
			}
			if conf >= 95 && conf > bestConfidence {
				bestConfidence = conf
				bestMatchedSignals = matchedSignals
				foundIdx = idx
			}
		}

		if foundIdx >= 0 {
			// Log audit for successful merge
			fmt.Printf("\n--- MERGED ---\nEntity: %s\nMatched On:\n", resolved[foundIdx].Name)
			for _, sig := range bestMatchedSignals {
				fmt.Printf("✓ %s\n", sig)
			}
			fmt.Printf("Confidence: %d\n--------------\n", bestConfidence)

			resolved[foundIdx] = mergeTwo(resolved[foundIdx], c, bestMatchedSignals)
		} else {
			if collisionCandidate != "" {
				fmt.Printf("\n--- NOT MERGED ---\nEntity: %s (vs %s)\nReason:\n%s\nCreated new entity: %s\n------------------\n", c.Name, collisionCandidate, collisionReason, c.Name)
			}
			resolved = append(resolved, c)
		}
	}

	return resolved
}

func CalculateConfidence(a, b CandidateCompany) (int, []string, string) {
	var score int
	var matchedSignals []string

	// Normalizations
	urlA := NormalizeLinkedInURL(a.LinkedInURL)
	urlB := NormalizeLinkedInURL(b.LinkedInURL)
	domA := cleanDomain(a.Website)
	domB := cleanDomain(b.Website)
	slugA := ExtractSlug(a.LinkedInURL)
	slugB := ExtractSlug(b.LinkedInURL)
	normNameA := NormalizeName(a.Name)
	normNameB := NormalizeName(b.Name)

	// Hard Rules: Check for mismatches
	if urlA != "" && urlB != "" && urlA != urlB {
		return 0, nil, "LinkedIn URL differs"
	}
	if domA != "" && domB != "" && domA != domB {
		return 0, nil, "Website differs"
	}
	if slugA != "" && slugB != "" && slugA != slugB {
		return 0, nil, "LinkedIn slug differs"
	}

	// Tier 1: Exact LinkedIn URL Match
	if urlA != "" && urlB != "" && urlA == urlB {
		score += 100
		matchedSignals = append(matchedSignals, "LinkedIn URL")
	}

	// Tier 2: Website Domain Match
	if domA != "" && domB != "" && domA == domB {
		score += 95
		matchedSignals = append(matchedSignals, "Website")
	}

	// Tier 3: LinkedIn Slug Match
	if slugA != "" && slugB != "" && slugA == slugB {
		score += 95
		matchedSignals = append(matchedSignals, "LinkedIn Slug")
	}

	// Tier 4: Exact Canonical Name Match
	if normNameA != "" && normNameB != "" && normNameA == normNameB {
		score += 90
		matchedSignals = append(matchedSignals, "Canonical Name")
	}

	// Tier 5: Strong Metadata Matches
	// 1. Industry
	indA := strings.ToLower(strings.TrimSpace(a.Industry))
	indB := strings.ToLower(strings.TrimSpace(b.Industry))
	if indA != "" && indA != "unknown" && indA == indB {
		score += 10
		matchedSignals = append(matchedSignals, "Industry")
	}

	// 2. Employee Range
	empA := NormalizeEmployeeRange(a.EmployeeCount)
	empB := NormalizeEmployeeRange(b.EmployeeCount)
	if empA != "" && empA != "unknown" && empA == empB {
		score += 10
		matchedSignals = append(matchedSignals, "Employee Range")
	}

	// 3. Location
	locA := strings.ToLower(strings.TrimSpace(a.Location))
	locB := strings.ToLower(strings.TrimSpace(b.Location))
	if locA != "" && locA != "unknown" && locA == locB {
		score += 10
		matchedSignals = append(matchedSignals, "Location")
	}

	if score < 95 {
		return score, matchedSignals, "Confidence below threshold, only fuzzy name matched"
	}

	return score, matchedSignals, ""
}

func NormalizeLinkedInURL(urlStr string) string {
	if urlStr == "" {
		return ""
	}
	slug := ExtractSlug(urlStr)
	if slug != "" {
		return "linkedin.com/company/" + slug
	}

	// Fallback for non-company URLs
	urlStr = strings.ToLower(strings.TrimSpace(urlStr))
	urlStr = strings.TrimPrefix(urlStr, "https://")
	urlStr = strings.TrimPrefix(urlStr, "http://")
	urlStr = strings.TrimPrefix(urlStr, "www.")

	if idx := strings.Index(urlStr, "?"); idx >= 0 {
		urlStr = urlStr[:idx]
	}
	if idx := strings.Index(urlStr, "#"); idx >= 0 {
		urlStr = urlStr[:idx]
	}
	urlStr = strings.TrimSuffix(urlStr, "/")
	return urlStr
}

func ExtractSlug(linkedinURL string) string {
	if linkedinURL == "" {
		return ""
	}
	urlStr := strings.ToLower(strings.TrimSpace(linkedinURL))
	urlStr = strings.TrimPrefix(urlStr, "https://")
	urlStr = strings.TrimPrefix(urlStr, "http://")
	urlStr = strings.TrimPrefix(urlStr, "www.")

	if idx := strings.Index(urlStr, "?"); idx >= 0 {
		urlStr = urlStr[:idx]
	}
	if idx := strings.Index(urlStr, "#"); idx >= 0 {
		urlStr = urlStr[:idx]
	}

	if strings.Contains(urlStr, "linkedin.com/company/") {
		urlStr = strings.TrimPrefix(urlStr, "linkedin.com/company/")
		if idx := strings.Index(urlStr, "/"); idx >= 0 {
			urlStr = urlStr[:idx]
		}
		return strings.TrimSpace(urlStr)
	}

	if strings.Contains(urlStr, "linkedin.com/in/") {
		urlStr = strings.TrimPrefix(urlStr, "linkedin.com/in/")
		if idx := strings.Index(urlStr, "/"); idx >= 0 {
			urlStr = urlStr[:idx]
		}
		return strings.TrimSpace(urlStr)
	}

	return ""
}

func cleanDomain(website string) string {
	if website == "" {
		return ""
	}
	d := strings.ToLower(strings.TrimSpace(website))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.Index(d, "/"); idx >= 0 {
		d = d[:idx]
	}
	return d
}

func cleanLinkedInSuffixes(name string) string {
	nameLower := strings.ToLower(name)

	// Remove "| linkedin"
	if idx := strings.Index(nameLower, "| linkedin"); idx >= 0 {
		name = name[:idx]
		nameLower = strings.ToLower(name)
	}

	// Remove ": overview"
	if idx := strings.Index(nameLower, ": overview"); idx >= 0 {
		name = name[:idx]
		nameLower = strings.ToLower(name)
	}

	// Remove "overview" if it ends with it
	name = strings.TrimSpace(name)
	if strings.HasSuffix(strings.ToLower(name), " overview") {
		name = name[:len(name)-len(" overview")]
	}

	return strings.TrimSpace(name)
}

func NormalizeName(name string) string {
	name = cleanLinkedInSuffixes(name)
	name = strings.ToLower(name)
	suffixes := []string{
		"inc.", "inc", "llc", "ltd.", "ltd", "pvt.", "pvt", "gmbh", "sas", "limited", "corporation", "company", "co.", "co", "corp.", "corp",
	}

	name = strings.ReplaceAll(name, "™", "")
	name = strings.ReplaceAll(name, "®", "")

	// Remove punctuation
	var sb strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' {
			sb.WriteRune(r)
		}
	}
	cleaned := sb.String()

	words := strings.Fields(cleaned)
	var finalWords []string
	for _, w := range words {
		isSuffix := false
		for _, s := range suffixes {
			if w == s {
				isSuffix = true
				break
			}
		}
		if !isSuffix {
			finalWords = append(finalWords, w)
		}
	}
	return strings.Join(finalWords, "")
}

func NormalizeEmployeeRange(emp string) string {
	emp = strings.ToLower(strings.TrimSpace(emp))
	if emp == "" || emp == "unknown" || emp == "n/a" {
		return "unknown"
	}
	emp = strings.ReplaceAll(emp, ",", "")
	return emp
}

func ResolveStableID(c CandidateCompany) string {
	if slug := ExtractSlug(c.LinkedInURL); slug != "" {
		return slug
	}
	if dom := cleanDomain(c.Website); dom != "" {
		return dom
	}
	if c.ID != "" {
		return c.ID
	}
	return NewUUID()
}

func NewUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40 // Version 4
	b[8] = (b[8] & 0x3f) | 0x80 // Variant is 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func mergeTwo(dest, src CandidateCompany, matched []string) CandidateCompany {
	dest.Name = chooseBestField(dest.Name, src.Name)
	dest.LinkedInURL = chooseBestField(dest.LinkedInURL, src.LinkedInURL)
	dest.Website = chooseBestField(dest.Website, src.Website)
	dest.About = chooseBestField(dest.About, src.About)
	dest.Description = chooseBestField(dest.Description, src.Description)
	dest.Industry = chooseBestField(dest.Industry, src.Industry)
	dest.EmployeeCount = chooseBestField(dest.EmployeeCount, src.EmployeeCount)
	dest.Followers = chooseBestField(dest.Followers, src.Followers)
	dest.Headquarters = chooseBestField(dest.Headquarters, src.Headquarters)
	dest.Location = chooseBestField(dest.Location, src.Location)
	dest.Founded = chooseBestField(dest.Founded, src.Founded)
	dest.CompanyType = chooseBestField(dest.CompanyType, src.CompanyType)
	dest.WebsiteDomain = chooseBestField(dest.WebsiteDomain, src.WebsiteDomain)
	dest.ProfileCompleteness = chooseBestField(dest.ProfileCompleteness, src.ProfileCompleteness)

	// Ensure the merged entity has the most stable ID
	dest.ID = ResolveStableID(dest)

	// Preserve Provenance
	dest.DiscoveryCount += src.DiscoveryCount
	dest.FirstSeen = minTime(dest.FirstSeen, src.FirstSeen)
	dest.LastSeen = maxTime(dest.LastSeen, src.LastSeen)

	for _, q := range src.DiscoveredFromQueries {
		if !contains(dest.DiscoveredFromQueries, q) {
			dest.DiscoveredFromQueries = append(dest.DiscoveredFromQueries, q)
		}
	}
	for _, url := range src.SourceURLs {
		if !contains(dest.SourceURLs, url) {
			dest.SourceURLs = append(dest.SourceURLs, url)
		}
	}
	if dest.LinkedInURL != "" && !contains(dest.SourceURLs, dest.LinkedInURL) {
		dest.SourceURLs = append(dest.SourceURLs, dest.LinkedInURL)
	}
	if src.LinkedInURL != "" && !contains(dest.SourceURLs, src.LinkedInURL) {
		dest.SourceURLs = append(dest.SourceURLs, src.LinkedInURL)
	}

	for _, spec := range src.Specialities {
		if !contains(dest.Specialities, spec) {
			dest.Specialities = append(dest.Specialities, spec)
		}
	}

	for _, post := range src.Posts {
		postURL := strings.ToLower(strings.TrimSpace(post.URL))
		duplicate := false
		for _, existing := range dest.Posts {
			if strings.ToLower(strings.TrimSpace(existing.URL)) == postURL {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dest.Posts = append(dest.Posts, post)
		}
	}

	for _, ev := range src.Evidences {
		evURL := strings.ToLower(strings.TrimSpace(ev.PageURL))
		duplicate := false
		for _, existing := range dest.Evidences {
			if strings.ToLower(strings.TrimSpace(existing.PageURL)) == evURL {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dest.Evidences = append(dest.Evidences, ev)
		}
	}

	for _, sig := range src.Signals {
		if !contains(dest.Signals, sig) {
			dest.Signals = append(dest.Signals, sig)
		}
	}

	for _, srcName := range src.DiscoverySources {
		if !contains(dest.DiscoverySources, srcName) {
			dest.DiscoverySources = append(dest.DiscoverySources, srcName)
		}
	}

	for _, sig := range matched {
		if !contains(dest.MatchedSignals, sig) {
			dest.MatchedSignals = append(dest.MatchedSignals, sig)
		}
	}

	return dest
}

func chooseBestField(a, b string) string {
	aClean := strings.ToLower(strings.TrimSpace(a))
	bClean := strings.ToLower(strings.TrimSpace(b))

	isInvalid := func(val string) bool {
		return val == "" || val == "unknown" || val == "n/a" || val == "empty"
	}

	if isInvalid(aClean) {
		return b
	}
	if isInvalid(bClean) {
		return a
	}

	if len(b) > len(a) {
		return b
	}
	return a
}

func contains(arr []string, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	for _, item := range arr {
		if strings.ToLower(strings.TrimSpace(item)) == term {
			return true
		}
	}
	return false
}

func minTime(t1, t2 string) string {
	if t1 == "" {
		return t2
	}
	if t2 == "" {
		return t1
	}
	p1, err1 := time.Parse(time.RFC3339, t1)
	p2, err2 := time.Parse(time.RFC3339, t2)
	if err1 != nil {
		return t2
	}
	if err2 != nil {
		return t1
	}
	if p1.Before(p2) {
		return t1
	}
	return t2
}

func maxTime(t1, t2 string) string {
	if t1 == "" {
		return t2
	}
	if t2 == "" {
		return t1
	}
	p1, err1 := time.Parse(time.RFC3339, t1)
	p2, err2 := time.Parse(time.RFC3339, t2)
	if err1 != nil {
		return t2
	}
	if err2 != nil {
		return t1
	}
	if p1.After(p2) {
		return t1
	}
	return t2
}
