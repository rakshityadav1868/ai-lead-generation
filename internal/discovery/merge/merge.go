package merge

import (
	"crypto/rand"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type EvidenceType string

const (
	EvidenceTypeHiring        EvidenceType = "Hiring"
	EvidenceTypeFunding       EvidenceType = "Funding"
	EvidenceTypeTechnology    EvidenceType = "Technology"
	EvidenceTypeCompetitor    EvidenceType = "Competitor"
	EvidenceTypeFounderPost   EvidenceType = "FounderPost"
	EvidenceTypeEmployeePost  EvidenceType = "EmployeePost"
	EvidenceTypeNews          EvidenceType = "News"
	EvidenceTypeCommunity     EvidenceType = "Community"
	EvidenceTypeWebsite       EvidenceType = "Website"
	EvidenceTypeIntegration   EvidenceType = "Integration"
	EvidenceTypePlannerQuery  EvidenceType = "PlannerQuery"
	EvidenceTypeExpandedQuery EvidenceType = "ExpandedQuery"
)

// EvidenceParserVersion identifies the extraction code that produced an
// evidence item, stamped into every Evidence for provenance/auditability.
const EvidenceParserVersion = "discovery-parser/1.0"

type Evidence struct {
	Type        EvidenceType  `json:"type"`
	Source      string        `json:"source"`
	Query       string        `json:"query,omitempty"`
	Confidence  int           `json:"confidence"`
	Timestamp   time.Time     `json:"timestamp"`
	Description string        `json:"description"`
	Age         time.Duration `json:"age"`

	// Provenance (spec §7). Every evidence item records where it came from,
	// why it was extracted, and by which parser version.
	SourceURL        string `json:"source_url,omitempty"`
	ExtractionReason string `json:"extraction_reason,omitempty"`
	ParserVersion    string `json:"parser_version,omitempty"`
}

type DiscoveryEvent struct {
	Source    string    `json:"source"`
	Timestamp time.Time `json:"timestamp"`
	Query     string    `json:"query,omitempty"`
	URL       string    `json:"url,omitempty"`
}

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
	PostEvidences    []types.PostEvidence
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

	// Evidence Aggregation & Confidence Engine fields
	Evidence            []Evidence       `json:"evidence"`
	DiscoveryHistory    []DiscoveryEvent `json:"discovery_history"`
	PlannerQueries      []string         `json:"planner_queries"`
	ExpandedQueries     []string         `json:"expanded_queries"`
	LastUpdated         string           `json:"last_updated"`
	Confidence          int              `json:"confidence"`
	UniqueEvidenceCount int              `json:"unique_evidence_count"`
	ConfidenceReasons   []string         `json:"confidence_reasons"`

	// Query lineage metadata
	ParentQuery     string `json:"parent_query,omitempty"`
	ExpansionType   string `json:"expansion_type,omitempty"`
	PlannerCategory string `json:"planner_category,omitempty"`

	FieldProvenance map[string]parser.FieldProvenance `json:"field_provenance,omitempty"`

	EvidenceIDs   []string `json:"evidence_ids,omitempty"`
	Relationships []string `json:"relationships,omitempty"`

	// Enriched company profile schema fields
	BusinessModel        string   `json:"business_model,omitempty"`
	Technologies         []string `json:"technologies,omitempty"`
	BuyingSignals        []string `json:"buying_signals,omitempty"`
	Products             []string `json:"products,omitempty"`
	Services             []string `json:"services,omitempty"`
	Liveness             string   `json:"liveness,omitempty"`
	ExtractionConfidence int      `json:"extraction_confidence,omitempty"`
	ExtractionTimestamp  string   `json:"extraction_timestamp,omitempty"`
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
		if c.LastUpdated == "" {
			c.LastUpdated = c.LastSeen
		}
		if len(c.DiscoverySources) == 0 {
			c.DiscoverySources = []string{"LinkedIn Company Search"}
		}

		if len(c.Evidence) == 0 {
			fetchedAt := parseTimeSafely(c.FirstSeen)
			query := ""
			if len(c.DiscoveredFromQueries) > 0 {
				query = c.DiscoveredFromQueries[0]
			}
			c.InitializeEvidence(fetchedAt, query, c.ParentQuery, c.ExpansionType)
		} else {
			c.Rebuild()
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
	if dest.FieldProvenance == nil {
		dest.FieldProvenance = make(map[string]parser.FieldProvenance)
	}

	mergeFieldWithProv := func(field string, destVal *string, srcVal string) {
		oldVal := *destVal
		*destVal = chooseBestField(*destVal, srcVal)
		if *destVal == srcVal && srcVal != "" && srcVal != oldVal {
			if p, ok := src.FieldProvenance[field]; ok {
				dest.FieldProvenance[field] = p
			}
		}
	}

	mergeFieldWithProv("name", &dest.Name, src.Name)
	mergeFieldWithProv("linkedin_url", &dest.LinkedInURL, src.LinkedInURL)
	mergeFieldWithProv("website", &dest.Website, src.Website)
	mergeFieldWithProv("about", &dest.About, src.About)
	mergeFieldWithProv("description", &dest.Description, src.Description)
	mergeFieldWithProv("industry", &dest.Industry, src.Industry)
	mergeFieldWithProv("employees", &dest.EmployeeCount, src.EmployeeCount)
	mergeFieldWithProv("followers", &dest.Followers, src.Followers)
	mergeFieldWithProv("headquarters", &dest.Headquarters, src.Headquarters)
	mergeFieldWithProv("location", &dest.Location, src.Location)
	mergeFieldWithProv("founded", &dest.Founded, src.Founded)
	mergeFieldWithProv("company_type", &dest.CompanyType, src.CompanyType)
	dest.WebsiteDomain = chooseBestField(dest.WebsiteDomain, src.WebsiteDomain)
	dest.ProfileCompleteness = chooseBestField(dest.ProfileCompleteness, src.ProfileCompleteness)

	// Ensure the merged entity has the most stable ID
	dest.ID = ResolveStableID(dest)

	// Preserve Provenance
	dest.DiscoveryCount += src.DiscoveryCount
	dest.FirstSeen = minTime(dest.FirstSeen, src.FirstSeen)
	dest.LastSeen = maxTime(dest.LastSeen, src.LastSeen)
	dest.LastUpdated = maxTime(dest.LastUpdated, src.LastUpdated)
	if dest.LastUpdated == "" {
		dest.LastUpdated = dest.LastSeen
	}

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

	for _, pe := range src.PostEvidences {
		peURL := strings.ToLower(strings.TrimSpace(pe.URL))
		duplicate := false
		for _, existing := range dest.PostEvidences {
			if strings.ToLower(strings.TrimSpace(existing.URL)) == peURL {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dest.PostEvidences = append(dest.PostEvidences, pe)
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

	// Merge FieldProvenance
	for k, v := range src.FieldProvenance {
		if _, ok := dest.FieldProvenance[k]; !ok {
			dest.FieldProvenance[k] = v
		}
	}

	dest.EvidenceIDs = appendUniqueSlice(dest.EvidenceIDs, src.EvidenceIDs...)
	dest.Relationships = appendUniqueSlice(dest.Relationships, src.Relationships...)

	// Merge flat evidence and history
	dest.Evidence = append(dest.Evidence, src.Evidence...)
	dest.DiscoveryHistory = append(dest.DiscoveryHistory, src.DiscoveryHistory...)

	// Copy lineage fields if empty in destination
	if dest.ParentQuery == "" {
		dest.ParentQuery = src.ParentQuery
	}
	if dest.ExpansionType == "" {
		dest.ExpansionType = src.ExpansionType
	}
	if dest.PlannerCategory == "" {
		dest.PlannerCategory = src.PlannerCategory
	}

	dest.Rebuild()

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

func parseTimeSafely(tStr string) time.Time {
	if t, err := time.Parse(time.RFC3339, tStr); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", tStr); err == nil {
		return t
	}
	return time.Now()
}

func deduplicateStringSlice(arr []string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, s := range arr {
		clean := strings.ToLower(strings.TrimSpace(s))
		if clean == "" {
			continue
		}
		if !seen[clean] {
			seen[clean] = true
			out = append(out, s)
		}
	}
	return out
}

func deduplicateEvidenceSlice(arr []Evidence) []Evidence {
	var out []Evidence
	for _, item := range arr {
		exists := false
		for _, existing := range out {
			if existing.Type == item.Type &&
				existing.Source == item.Source &&
				existing.Query == item.Query &&
				existing.Description == item.Description {
				exists = true
				break
			}
		}
		if !exists {
			out = append(out, item)
		}
	}
	// Sort by timestamp ascending
	sort.Slice(out, func(i, j int) bool {
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}

func (c *CandidateCompany) InitializeEvidence(fetchedAt time.Time, query string, parentQuery string, expansionType string) {
	if c.FirstSeen == "" {
		c.FirstSeen = fetchedAt.Format(time.RFC3339)
	}
	if c.LastSeen == "" {
		c.LastSeen = fetchedAt.Format(time.RFC3339)
	}
	c.LastUpdated = fetchedAt.Format(time.RFC3339)

	// Add discovery history
	historySource := "LinkedIn Search"
	if len(c.DiscoverySources) > 0 {
		historySource = c.DiscoverySources[0]
	}
	c.DiscoveryHistory = append(c.DiscoveryHistory, DiscoveryEvent{
		Source:    historySource,
		Timestamp: fetchedAt,
		Query:     query,
		URL:       c.LinkedInURL,
	})

	// Add Website evidence if Website exists
	if c.Website != "" {
		c.Evidence = append(c.Evidence, Evidence{
			Type:             EvidenceTypeWebsite,
			Source:           "Website",
			Confidence:       90,
			Timestamp:        fetchedAt,
			Description:      fmt.Sprintf("Company website: %s", c.Website),
			SourceURL:        c.Website,
			ExtractionReason: "company website resolved from LinkedIn profile",
			ParserVersion:    EvidenceParserVersion,
		})
	}

	// Add Query evidence if query is present
	if query != "" {
		evType := EvidenceTypePlannerQuery
		if parentQuery != "" || expansionType != "" {
			evType = EvidenceTypeExpandedQuery
		}
		c.Evidence = append(c.Evidence, Evidence{
			Type:             evType,
			Source:           "Planner",
			Query:            query,
			Confidence:       80,
			Timestamp:        fetchedAt,
			Description:      fmt.Sprintf("Discovered via query: %s", query),
			SourceURL:        c.LinkedInURL,
			ExtractionReason: "discovered via planner/expansion query",
			ParserVersion:    EvidenceParserVersion,
		})
	}

	// Add Post evidence if we have posts
	for _, post := range c.Posts {
		isFounder := false
		pubLower := strings.ToLower(post.Publisher)
		if strings.Contains(pubLower, "founder") || strings.Contains(pubLower, "ceo") || strings.Contains(pubLower, "cto") || strings.Contains(pubLower, "co-founder") {
			isFounder = true
		}
		evType := EvidenceTypeEmployeePost
		if isFounder {
			evType = EvidenceTypeFounderPost
		}
		desc := post.PostText
		if len(desc) > 100 {
			desc = desc[:100] + "..."
		}
		c.Evidence = append(c.Evidence, Evidence{
			Type:             evType,
			Source:           "LinkedIn Post",
			Confidence:       70,
			Timestamp:        post.Timestamp,
			Description:      fmt.Sprintf("Post by %s: %s", post.Publisher, desc),
			SourceURL:        post.URL,
			ExtractionReason: "author/company resolved from LinkedIn post",
			ParserVersion:    EvidenceParserVersion,
		})
	}

	c.Rebuild()
}

func (c *CandidateCompany) Rebuild() {
	// Propagate buying signals from PostEvidences to Signals
	for _, pe := range c.PostEvidences {
		for _, sig := range pe.BuyingSignals {
			if !contains(c.Signals, sig) {
				c.Signals = append(c.Signals, sig)
			}
		}
	}

	// Add PostEvidences to the flat Evidence list
	for _, pe := range c.PostEvidences {
		evType := EvidenceTypeEmployeePost // Default
		// Heuristic to check if author looks like a founder/executive if we can,
		// or if we just default.
		desc := pe.Text
		if len(desc) > 100 {
			desc = desc[:100] + "..."
		}
		c.Evidence = append(c.Evidence, Evidence{
			Type:        evType,
			Source:      "LinkedIn Post Resolution",
			Confidence:  pe.Confidence,
			Timestamp:   pe.Published,
			Description: fmt.Sprintf("Post by %s: %s (Method: %s)", pe.Author, desc, pe.ResolutionMethod),
		})
	}

	// Deduplicate fields
	c.Specialities = deduplicateStringSlice(c.Specialities)
	c.DiscoverySources = deduplicateStringSlice(c.DiscoverySources)
	c.DiscoveredFromQueries = deduplicateStringSlice(c.DiscoveredFromQueries)
	c.SourceURLs = deduplicateStringSlice(c.SourceURLs)
	c.MatchedSignals = deduplicateStringSlice(c.MatchedSignals)

	// Rebuild PlannerQueries and ExpandedQueries list from Evidence list
	var plannerQs []string
	var expandedQs []string
	for _, ev := range c.Evidence {
		if ev.Type == EvidenceTypePlannerQuery && ev.Query != "" {
			plannerQs = append(plannerQs, ev.Query)
		} else if ev.Type == EvidenceTypeExpandedQuery && ev.Query != "" {
			expandedQs = append(expandedQs, ev.Query)
		}
	}
	c.PlannerQueries = deduplicateStringSlice(plannerQs)
	c.ExpandedQueries = deduplicateStringSlice(expandedQs)

	// Add Signals to Evidence list
	for _, sig := range c.Signals {
		evType := EvidenceTypeTechnology // Default
		lowSig := strings.ToLower(sig)
		sourceName := "Signal Extractor"
		description := sig

		if strings.Contains(lowSig, "hiring") {
			evType = EvidenceTypeHiring
		} else if strings.Contains(lowSig, "funding") || strings.Contains(lowSig, "growth event") || strings.Contains(lowSig, "series") || strings.Contains(lowSig, "seed") {
			evType = EvidenceTypeFunding
		} else if strings.Contains(lowSig, "competitor") {
			evType = EvidenceTypeCompetitor
		} else if strings.Contains(lowSig, "tech") {
			evType = EvidenceTypeTechnology
		} else if strings.Contains(lowSig, "integration") {
			evType = EvidenceTypeIntegration
		} else if strings.Contains(lowSig, "community") || strings.Contains(lowSig, "discord") || strings.Contains(lowSig, "slack") {
			evType = EvidenceTypeCommunity
		} else if strings.Contains(lowSig, "news") {
			evType = EvidenceTypeNews
		}

		c.Evidence = append(c.Evidence, Evidence{
			Type:        evType,
			Source:      sourceName,
			Confidence:  85,
			Timestamp:   parseTimeSafely(c.LastSeen),
			Description: description,
		})
	}

	// Deduplicate evidence slice
	c.Evidence = deduplicateEvidenceSlice(c.Evidence)
	c.UniqueEvidenceCount = len(c.Evidence)

	// Calculate and update confidence score
	c.Confidence = c.CalculateConfidenceScore()

	// Update Age/Freshness for all evidence
	now := time.Now()
	for i := range c.Evidence {
		if !c.Evidence[i].Timestamp.IsZero() {
			c.Evidence[i].Age = now.Sub(c.Evidence[i].Timestamp)
		}
	}

	// Update explainable reasons
	uniqueTypes := make(map[EvidenceType]bool)
	for _, ev := range c.Evidence {
		uniqueTypes[ev.Type] = true
	}

	var reasons []string
	if uniqueTypes[EvidenceTypeWebsite] {
		reasons = append(reasons, "✓ Website Verified")
	}
	if uniqueTypes[EvidenceTypeHiring] {
		reasons = append(reasons, "✓ Hiring")
	}
	if uniqueTypes[EvidenceTypeFunding] {
		reasons = append(reasons, "✓ Funding")
	}
	if uniqueTypes[EvidenceTypeFounderPost] {
		reasons = append(reasons, "✓ Founder discussing AI/pain points")
	}
	if uniqueTypes[EvidenceTypeEmployeePost] {
		reasons = append(reasons, "✓ Employee posts")
	}
	if uniqueTypes[EvidenceTypeTechnology] {
		reasons = append(reasons, "✓ Verified Technology stack")
	}
	if uniqueTypes[EvidenceTypeCompetitor] {
		reasons = append(reasons, "✓ Competitor mentions detected")
	}
	if uniqueTypes[EvidenceTypeIntegration] {
		reasons = append(reasons, "✓ Integrations detected")
	}
	if uniqueTypes[EvidenceTypeNews] {
		reasons = append(reasons, "✓ News mentions")
	}
	if uniqueTypes[EvidenceTypeCommunity] {
		reasons = append(reasons, "✓ Community activity")
	}
	c.ConfidenceReasons = reasons
}

func (c *CandidateCompany) CalculateConfidenceScore() int {
	var score int
	uniqueTypes := make(map[EvidenceType]bool)
	for _, ev := range c.Evidence {
		uniqueTypes[ev.Type] = true
	}

	// 1. Diversity base points
	if uniqueTypes[EvidenceTypeWebsite] {
		score += 10
	}
	if uniqueTypes[EvidenceTypeFounderPost] {
		score += 15
	}
	if uniqueTypes[EvidenceTypeEmployeePost] {
		score += 5
	}
	if uniqueTypes[EvidenceTypeHiring] {
		score += 20
	}
	if uniqueTypes[EvidenceTypeFunding] {
		score += 20
	}
	if uniqueTypes[EvidenceTypeTechnology] {
		score += 10
	}
	if uniqueTypes[EvidenceTypeCompetitor] {
		score += 15
	}
	if uniqueTypes[EvidenceTypeIntegration] {
		score += 10
	}
	if uniqueTypes[EvidenceTypeNews] {
		score += 10
	}
	if uniqueTypes[EvidenceTypeCommunity] {
		score += 10
	}
	if uniqueTypes[EvidenceTypePlannerQuery] {
		score += 5
	}
	if uniqueTypes[EvidenceTypeExpandedQuery] {
		score += 5
	}

	// 2. Count contribution (duplicate type bonus)
	typeCounts := make(map[EvidenceType]int)
	for _, ev := range c.Evidence {
		typeCounts[ev.Type]++
	}
	var countBonus int
	for _, count := range typeCounts {
		if count > 1 {
			countBonus += (count - 1) * 3
		}
	}
	if countBonus > 30 {
		countBonus = 30
	}
	score += countBonus

	// Clamp score to 0-100
	if score > 100 {
		score = 100
	}
	return score
}

func appendUniqueSlice(dest []string, src ...string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range dest {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range src {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
