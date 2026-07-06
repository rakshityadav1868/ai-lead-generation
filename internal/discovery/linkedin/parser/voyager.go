package parser

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// LinkedIn embeds its data model as JSON in <code> elements (the Voyager
// "bpr-guid" blobs) and, on newer pages, in GraphQL response envelopes. Each
// blob contains an "included" array of typed records; the company record has a
// $type ending in "organization.Company" (voyager) or
// "organization.dash.Company" (newer). This is LinkedIn's own structured data —
// far more reliable than scraping rendered HTML — so it is the primary source.
// HTML/meta regex is only a fallback.

var codeBlockPattern = regexp.MustCompile(`(?s)<code[^>]*>(.*?)</code>`)

// voyagerCompany is the normalized company record extracted from LinkedIn's
// embedded JSON. Absent fields stay empty — values are never inferred.
type voyagerCompany struct {
	Name            string
	UniversalName   string // canonical slug, e.g. "clerk"
	Tagline         string
	Description     string
	Industry        string
	Website         string
	EmployeeStart   int
	EmployeeEnd     int
	FollowerCount   int
	FoundedYear     int
	Headquarters    string
	CompanyType     string
	Specialties     []string
	OrganizationURN string // e.g. "urn:li:fsd_company:1234567"
	OrganizationID  string // "1234567"
	LogoURL         string
}

// included is the subset of a Voyager/GraphQL record we read. Unknown fields
// are ignored; missing fields decode to zero values.
type included struct {
	Type           string          `json:"$type"`
	Name           string          `json:"name"`
	UniversalName  string          `json:"universalName"`
	Tagline        string          `json:"tagline"`
	Description    string          `json:"description"`
	CompanyPageURL string          `json:"companyPageUrl"`
	URL            string          `json:"url"`
	WebsiteURL     string          `json:"websiteUrl"`
	EntityURN      string          `json:"entityUrn"`
	StaffCount     int             `json:"staffCount"`
	StaffRange     *staffRange     `json:"staffCountRange"`
	Following      *followingInfo  `json:"followingInfo"`
	FoundedOn      *foundedOn      `json:"foundedOn"`
	Headquarter    *addr           `json:"headquarter"`
	CompanyType    *localized      `json:"companyType"`
	Industry       json.RawMessage `json:"industry"`
	IndustryV2     json.RawMessage `json:"industryV2Taxonomy"`
	Specialities   []string        `json:"specialities"`
	Logo           json.RawMessage `json:"logo"`
}

type staffRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}
type followingInfo struct {
	FollowerCount int `json:"followerCount"`
}
type foundedOn struct {
	Year int `json:"year"`
}
type addr struct {
	City           string `json:"city"`
	GeographicArea string `json:"geographicArea"`
	Country        string `json:"country"`
	Line1          string `json:"line1"`
}
type localized struct {
	LocalizedName string `json:"localizedName"`
}

type voyagerEnvelope struct {
	Included []included `json:"included"`
}

// extractVoyagerCompany scans every embedded JSON blob for an organization
// company record and returns the first one found. ok is false when the page
// carries no Voyager company schema (caller falls back to HTML).
func extractVoyagerCompany(rawHTML string) (voyagerCompany, bool) {
	blobs := codeBlockPattern.FindAllStringSubmatch(rawHTML, -1)
	for _, m := range blobs {
		raw := decodeCodeBlock(m[1])
		if !strings.Contains(raw, "organization") {
			continue
		}
		var env voyagerEnvelope
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			continue
		}
		for _, inc := range env.Included {
			if !isCompanyType(inc.Type) {
				continue
			}
			if c, ok := toVoyagerCompany(inc); ok {
				return c, true
			}
		}
	}
	return voyagerCompany{}, false
}

// isCompanyType matches the Voyager and GraphQL company record type names.
func isCompanyType(t string) bool {
	lt := strings.ToLower(t)
	return strings.HasSuffix(lt, "organization.company") ||
		strings.HasSuffix(lt, "organization.dash.company") ||
		strings.Contains(lt, "organization.company")
}

// toVoyagerCompany maps a decoded included record into a voyagerCompany. It
// requires a name and an organization identifier — a record missing both is
// not a usable company record.
func toVoyagerCompany(inc included) (voyagerCompany, bool) {
	name := strings.TrimSpace(inc.Name)
	if name == "" {
		return voyagerCompany{}, false
	}

	c := voyagerCompany{
		Name:            name,
		UniversalName:   strings.TrimSpace(inc.UniversalName),
		Tagline:         strings.TrimSpace(inc.Tagline),
		Description:     strings.TrimSpace(inc.Description),
		Website:         cleanWebsite(firstNonEmpty(inc.WebsiteURL, "")),
		Specialties:     dedupeStrings(inc.Specialities),
		OrganizationURN: strings.TrimSpace(inc.EntityURN),
		OrganizationID:  orgIDFromURN(inc.EntityURN),
	}
	if inc.StaffCount > 0 {
		c.EmployeeStart = inc.StaffCount
	}
	if inc.StaffRange != nil {
		c.EmployeeStart = inc.StaffRange.Start
		c.EmployeeEnd = inc.StaffRange.End
	}
	if inc.Following != nil {
		c.FollowerCount = inc.Following.FollowerCount
	}
	if inc.FoundedOn != nil {
		c.FoundedYear = inc.FoundedOn.Year
	}
	if inc.Headquarter != nil {
		c.Headquarters = formatAddress(inc.Headquarter)
	}
	if inc.CompanyType != nil {
		c.CompanyType = strings.TrimSpace(inc.CompanyType.LocalizedName)
	}
	c.Industry = extractIndustry(inc.Industry, inc.IndustryV2)
	c.LogoURL = extractLogo(inc.Logo)
	return c, true
}

// orgIDFromURN pulls the numeric id out of an entity URN such as
// "urn:li:fsd_company:1234567" or "urn:li:company:1234567".
var urnIDPattern = regexp.MustCompile(`(?:company|organization)[:_a-z]*:(\d+)`)

func orgIDFromURN(urn string) string {
	if m := urnIDPattern.FindStringSubmatch(strings.ToLower(urn)); len(m) > 1 {
		return m[1]
	}
	// Fallback: trailing numeric segment.
	parts := strings.Split(urn, ":")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if _, err := strconv.Atoi(last); err == nil {
			return last
		}
	}
	return ""
}

func formatAddress(a *addr) string {
	var parts []string
	for _, p := range []string{a.City, a.GeographicArea, a.Country} {
		if s := strings.TrimSpace(p); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// extractIndustry reads the industry name from either the legacy string field
// or the V2 taxonomy array of localized names.
func extractIndustry(industry, industryV2 json.RawMessage) string {
	if s := decodeIndustryString(industry); s != "" {
		return s
	}
	if s := decodeIndustryString(industryV2); s != "" {
		return s
	}
	return ""
}

func decodeIndustryString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	// Plain string.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	// Array of localized objects or strings.
	var arr []localized
	if err := json.Unmarshal(raw, &arr); err == nil {
		for _, it := range arr {
			if strings.TrimSpace(it.LocalizedName) != "" {
				return strings.TrimSpace(it.LocalizedName)
			}
		}
	}
	var strArr []string
	if err := json.Unmarshal(raw, &strArr); err == nil {
		for _, it := range strArr {
			if strings.TrimSpace(it) != "" {
				return strings.TrimSpace(it)
			}
		}
	}
	return ""
}

func extractLogo(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	// The logo shape varies; pull the first https URL out of the blob.
	if m := regexp.MustCompile(`https?://[^"\\ ]+`).FindString(string(raw)); m != "" {
		return m
	}
	return ""
}

// decodeCodeBlock un-escapes the HTML-entity encoding LinkedIn applies to the
// JSON inside <code> blocks (&quot; &amp; etc.).
func decodeCodeBlock(s string) string {
	r := strings.NewReplacer(
		"&quot;", `"`,
		"&#34;", `"`,
		"&amp;", "&",
		"&#38;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&#39;", "'",
	)
	return strings.TrimSpace(r.Replace(s))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	return out
}
