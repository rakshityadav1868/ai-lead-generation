package parser

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// CompanyEntity is the parsed LinkedIn company record. Every populated field is
// extracted from the page (Voyager JSON preferred, HTML fallback); nothing is
// inferred or fabricated. Absent fields are left empty (not "Unknown") so
// completeness scoring and website enrichment can reason about what is missing.
type CompanyEntity struct {
	Name          string   `json:"name"`
	CanonicalName string   `json:"canonical_name"` // universalName / slug
	LinkedInURL   string   `json:"linkedin_url"`
	Website       string   `json:"website"`
	WebsiteDomain string   `json:"website_domain"`
	About         string   `json:"about"`
	Description   string   `json:"description"`
	Tagline       string   `json:"tagline"`
	Followers     string   `json:"followers"`
	Industry      string   `json:"industry"`
	Employees     string   `json:"employees"`      // display string, e.g. "51-200"
	EmployeeRange string   `json:"employee_range"` // same as Employees, explicit
	CompanySize   string   `json:"company_size"`   // human label, e.g. "51-200 employees"
	Headquarters  string   `json:"headquarters"`
	Location      string   `json:"location"`
	Founded       string   `json:"founded"`
	CompanyType   string   `json:"company_type"`
	Specialties   []string `json:"specialties"`

	// Structured identity from LinkedIn's data model.
	OrganizationURN string `json:"organization_urn"`
	OrganizationID  string `json:"organization_id"`
	LogoURL         string `json:"logo_url"`

	// Provenance / parser certainty (feeds confidence derivation downstream).
	Source          string `json:"source"`           // "voyager" | "html" | "mock"
	ParserCertainty int    `json:"parser_certainty"` // 0-100
}

// ParseCompany parses a collected LinkedIn company page into a CompanyEntity.
// It rejects non-company kinds and interstitial/anti-bot pages with a typed
// *ParseError — such pages never become candidate companies. LinkedIn's
// embedded Voyager JSON is the primary source; HTML/meta regex is the fallback.
func ParseCompany(page types.RawPage) (*CompanyEntity, error) {
	url := page.URL
	kind := classifier.ClassifyURL(url)
	if !classifier.IsCompanyLike(kind) {
		return nil, newParseError(ErrNotCompanyLike, url,
			fmt.Sprintf("kind %q; only company, showcase, and school pages are accepted", kind))
	}

	htmlVal := page.HTML
	lowURL := strings.ToLower(url)

	// Mock pages (tests / MOCK_LINKEDIN) short-circuit before validation.
	if strings.Contains(htmlVal, "<!-- MOCK COMPANY PAGE") {
		e := getMockCompanyEntity(lowURL)
		e.Source = "mock"
		e.ParserCertainty = 100
		finalizeEntity(e, url)
		return e, nil
	}

	// Strict page validation: reject interstitial / blocked / anti-bot pages.
	if code, blocked := detectBlockedPage(htmlVal); blocked {
		return nil, newParseError(code, url, "page is not a real company profile")
	}

	// Primary source: LinkedIn embedded Voyager / GraphQL JSON.
	if vc, ok := extractVoyagerCompany(htmlVal); ok {
		e := fromVoyager(vc, url)
		if errCode, bad := validateName(e.Name); bad {
			return nil, newParseError(errCode, url, "parsed name is empty or placeholder")
		}
		// A real Voyager capture carries an organization identifier; its
		// absence means a malformed/partial page, not a valid company.
		if e.OrganizationID == "" && e.OrganizationURN == "" {
			return nil, newParseError(ErrMissingOrgID, url, "voyager record has no organization identifier")
		}
		finalizeEntity(e, url)
		return e, nil
	}

	// Fallback: HTML / meta extraction (logged-out or non-Voyager markup).
	e := fromHTML(htmlVal, url)
	if errCode, bad := validateName(e.Name); bad {
		return nil, newParseError(errCode, url, "parsed name is empty or placeholder")
	}
	finalizeEntity(e, url)
	return e, nil
}

// fromVoyager maps a voyagerCompany into a CompanyEntity.
func fromVoyager(vc voyagerCompany, url string) *CompanyEntity {
	e := &CompanyEntity{
		Name:            vc.Name,
		CanonicalName:   vc.UniversalName,
		LinkedInURL:     url,
		Website:         vc.Website,
		About:           vc.Description,
		Description:     vc.Description,
		Tagline:         vc.Tagline,
		Industry:        vc.Industry,
		Headquarters:    vc.Headquarters,
		Location:        vc.Headquarters,
		CompanyType:     vc.CompanyType,
		Specialties:     vc.Specialties,
		OrganizationURN: vc.OrganizationURN,
		OrganizationID:  vc.OrganizationID,
		LogoURL:         vc.LogoURL,
		Source:          "voyager",
		ParserCertainty: 95,
	}
	if vc.FollowerCount > 0 {
		e.Followers = strconv.Itoa(vc.FollowerCount)
	}
	if vc.FoundedYear > 0 {
		e.Founded = strconv.Itoa(vc.FoundedYear)
	}
	if r := formatEmployeeRange(vc.EmployeeStart, vc.EmployeeEnd); r != "" {
		e.Employees = r
		e.EmployeeRange = r
		e.CompanySize = r + " employees"
	}
	return e
}

// fromHTML extracts a CompanyEntity from rendered HTML when no Voyager JSON is
// available. Lower parser certainty reflects the weaker source.
func fromHTML(htmlVal, url string) *CompanyEntity {
	title := extractRegex(htmlVal, `<title>([^<]+)</title>`)
	name := cleanCompanyName(title)

	description := extractRegex(htmlVal, `<meta name="description" content="([^"]+)"`)
	if description == "" {
		description = extractRegex(htmlVal, `<p class="[^"]*about[^"]*">([^<]+)</p>`)
	}
	description = html.UnescapeString(description)

	e := &CompanyEntity{
		Name:            name,
		LinkedInURL:     url,
		Website:         extractWebsite(htmlVal),
		About:           description,
		Description:     description,
		Industry:        extractRegex(htmlVal, `industry":"([^"]+)"`),
		OrganizationURN: extractRegex(htmlVal, `(urn:li:[a-z_]*company:\d+)`),
		Source:          "html",
		ParserCertainty: 55,
	}
	e.OrganizationID = orgIDFromURN(e.OrganizationURN)
	if m := regexp.MustCompile(`staffCountRange":\{"start":(\d+),"end":(\d+)\}`).FindStringSubmatch(htmlVal); len(m) == 3 {
		start, _ := strconv.Atoi(m[1])
		end, _ := strconv.Atoi(m[2])
		if r := formatEmployeeRange(start, end); r != "" {
			e.Employees = r
			e.EmployeeRange = r
			e.CompanySize = r + " employees"
		}
	}

	// Additional fallback extraction paths: schema.org JSON-LD and OpenGraph
	// meta fill any fields the title/meta scrape missed. Structured fallbacks
	// raise parser certainty above the bare title-only baseline.
	if enrichFromFallbacks(e, htmlVal) {
		e.ParserCertainty = 65
	}
	return e
}

// finalizeEntity fills derived fields that do not depend on the source: the
// website domain (from the resolved website) and the LinkedIn URL.
func finalizeEntity(e *CompanyEntity, url string) {
	if e.LinkedInURL == "" {
		e.LinkedInURL = url
	}
	if e.Website != "" {
		e.WebsiteDomain = DomainOf(e.Website)
	}
	if e.EmployeeRange == "" && e.Employees != "" {
		e.EmployeeRange = e.Employees
	}
}

// formatEmployeeRange renders a LinkedIn staff-count range as a display string
// (e.g. "51-200"). An open-ended upper bound renders as "5001+".
func formatEmployeeRange(start, end int) string {
	switch {
	case start <= 0 && end <= 0:
		return ""
	case end <= 0:
		return strconv.Itoa(start) + "+"
	case start <= 0:
		return "1-" + strconv.Itoa(end)
	default:
		return strconv.Itoa(start) + "-" + strconv.Itoa(end)
	}
}

// LinkedIn company pages embed the company website inside JSON blobs rather than
// as a plain anchor. The two most reliable sources are the `websiteUrl` field on
// the company record and the `VIEW_WEBSITE` call-to-action button.
var (
	websiteURLPattern = regexp.MustCompile(`"websiteUrl":"(https?://[^"]+)"`)
	websiteCTAPattern = regexp.MustCompile(`"type":"VIEW_WEBSITE"[^}]*?"url":"(https?://[^"]+)"`)
)

func extractWebsite(rawHTML string) string {
	if m := websiteURLPattern.FindStringSubmatch(rawHTML); len(m) > 1 {
		return cleanWebsite(m[1])
	}
	if m := websiteCTAPattern.FindStringSubmatch(rawHTML); len(m) > 1 {
		return cleanWebsite(m[1])
	}
	// Legacy fallback for older / logged-out markup where the website was a plain anchor.
	if w := extractRegex(rawHTML, `href="([^"]+)"[^>]*>\s*Visit website`); w != "" {
		return cleanWebsite(w)
	}
	return ""
}

// cleanWebsite decodes HTML entities (e.g. &amp;) and strips the UTM tracking
// query string that LinkedIn appends to outbound website links.
func cleanWebsite(raw string) string {
	w := html.UnescapeString(strings.TrimSpace(raw))
	if idx := strings.IndexAny(w, "?#"); idx >= 0 {
		w = w[:idx]
	}
	// Trim a single trailing slash for a canonical form (but never strip the
	// slashes in the scheme, e.g. "https://").
	if strings.HasSuffix(w, "/") && !strings.HasSuffix(w, "://") {
		w = strings.TrimRight(w, "/")
	}
	return w
}

// titleBadgePrefix matches the "(3) " unread-notification badge LinkedIn prepends
// to the page <title> when logged in.
var titleBadgePrefix = regexp.MustCompile(`^\(\d+\)\s*`)

// linkedInTabSuffixes are the section-tab names LinkedIn appends to a company
// page title as ": <Tab>" (the collector lands on the Overview tab).
var linkedInTabSuffixes = []string{
	"Overview", "About", "Posts", "Jobs", "People", "Life",
	"Videos", "Events", "Insights", "Products", "Home",
}

// cleanCompanyName turns a LinkedIn company page <title> such as
// "(3) GrackerAI: Overview | LinkedIn" into the bare company name "GrackerAI".
func cleanCompanyName(title string) string {
	name := title
	// Drop "| LinkedIn" (and anything after the first pipe).
	if idx := strings.Index(name, "|"); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimSpace(name)
	// Drop the leading "(N) " notification badge count.
	name = titleBadgePrefix.ReplaceAllString(name, "")
	// Drop a trailing ": <Tab>" section suffix (only known tab names, so real
	// company names containing a colon are left intact).
	for _, tab := range linkedInTabSuffixes {
		if strings.HasSuffix(name, ": "+tab) {
			name = strings.TrimSuffix(name, ": "+tab)
			break
		}
	}
	return strings.TrimSpace(name)
}

func extractRegex(html, pattern string) string {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(html)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

func getMockCompanyEntity(url string) *CompanyEntity {
	if strings.Contains(url, "clerk") {
		return &CompanyEntity{
			Name:         "Clerk",
			LinkedInURL:  "https://www.linkedin.com/company/clerk",
			Website:      "https://clerk.com",
			About:        "Developer-First Authentication and User Management Platform",
			Description:  "Clerk is a developer-first authentication platform built for Next.js, React, and modern web frameworks.",
			Followers:    "25000",
			Industry:     "Developer Tools",
			Employees:    "51-200",
			Headquarters: "San Francisco, CA",
			Founded:      "2020",
			CompanyType:  "Privately Held",
			Specialties:  []string{"Authentication", "User Management", "Next.js", "React", "Security"},
		}
	}
	if strings.Contains(url, "framer") {
		return &CompanyEntity{
			Name:         "Framer",
			LinkedInURL:  "https://www.linkedin.com/company/framer",
			Website:      "https://framer.com",
			About:        "Interactive Design & Website Generation Platform",
			Description:  "Framer is the design tool that does it all. Design your layout and generate React code.",
			Followers:    "30000",
			Industry:     "Design Software",
			Employees:    "11-50",
			Headquarters: "Amsterdam, Netherlands",
			Founded:      "2014",
			CompanyType:  "Privately Held",
			Specialties:  []string{"Design Tools", "Web Development", "Prototyping", "React"},
		}
	}
	if strings.Contains(url, "changedetection") {
		return &CompanyEntity{
			Name:         "ChangeDetection.io",
			LinkedInURL:  "https://www.linkedin.com/company/changedetection-io",
			Website:      "https://changedetection.io",
			About:        "Open source webpage change monitoring",
			Description:  "ChangeDetection.io is the leading webpage change detection and notification platform.",
			Followers:    "1500",
			Industry:     "Software Development",
			Employees:    "1-10",
			Headquarters: "Berlin, Germany",
			Founded:      "2021",
			CompanyType:  "Self-Employed",
			Specialties:  []string{"Web Monitoring", "Alerting", "Page Diffing", "Open Source"},
		}
	}
	if strings.Contains(url, "brandzaha") {
		return &CompanyEntity{
			Name:         "Brandzaha Creative Agency",
			LinkedInURL:  "https://www.linkedin.com/company/brandzaha-creative-agency",
			Website:      "https://brandzaha.com",
			About:        "Full-service design and marketing agency",
			Description:  "Brandzaha is a boutique marketing and design agency offering tailored creative solutions.",
			Followers:    "800",
			Industry:     "Marketing & Advertising",
			Employees:    "1-10",
			Headquarters: "New York, NY",
			Founded:      "2022",
			CompanyType:  "Privately Held",
			Specialties:  []string{"Branding", "Creative Assets", "Outsourcing"},
		}
	}

	return &CompanyEntity{
		Name:         "Generic Company",
		LinkedInURL:  url,
		Website:      "",
		About:        "Mock placeholder description.",
		Description:  "Mock placeholder description.",
		Followers:    "Unknown",
		Industry:     "Unknown",
		Employees:    "Unknown",
		Headquarters: "Unknown",
		Founded:      "Unknown",
		CompanyType:  "Unknown",
		Specialties:  nil,
	}
}
