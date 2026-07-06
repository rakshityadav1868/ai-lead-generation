package parser

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type CompanyEntity struct {
	Name         string   `json:"name"`
	LinkedInURL  string   `json:"linkedin_url"`
	Website      string   `json:"website"`
	About        string   `json:"about"`
	Description  string   `json:"description"`
	Followers    string   `json:"followers"`
	Industry     string   `json:"industry"`
	Employees    string   `json:"employees"`
	Headquarters string   `json:"headquarters"`
	Founded      string   `json:"founded"`
	CompanyType  string   `json:"company_type"`
	Specialties  []string `json:"specialties"`
}

func ParseCompany(page types.RawPage) (*CompanyEntity, error) {
	url := page.URL
	kind := classifier.ClassifyURL(url)
	if !classifier.IsCompanyLike(kind) {
		return nil, fmt.Errorf("parser: page %q has kind %q; only company, showcase, and school pages are accepted", url, kind)
	}

	htmlVal := page.HTML
	lowURL := strings.ToLower(url)

	// Check if this is a mock page comment
	if strings.Contains(htmlVal, "<!-- MOCK COMPANY PAGE") {
		return getMockCompanyEntity(lowURL), nil
	}

	// Parsing actual HTML details via standard meta/title extractors
	title := extractRegex(htmlVal, `<title>([^<]+)</title>`)
	name := cleanCompanyName(title)

	description := extractRegex(htmlVal, `<meta name="description" content="([^"]+)"`)
	if description == "" {
		description = extractRegex(htmlVal, `<p class="[^"]*about[^"]*">([^<]+)</p>`)
	}

	website := extractWebsite(htmlVal)

	industry := extractRegex(htmlVal, `industry":"([^"]+)"`)
	employees := extractRegex(htmlVal, `staffCountRange":{"start":\d+,"end":\d+}`)

	return &CompanyEntity{
		Name:         name,
		LinkedInURL:  url,
		Website:      website,
		About:        description,
		Description:  description,
		Followers:    "Unknown",
		Industry:     industry,
		Employees:    employees,
		Headquarters: "Unknown",
		Founded:      "Unknown",
		CompanyType:  "Unknown",
		Specialties:  nil,
	}, nil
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
