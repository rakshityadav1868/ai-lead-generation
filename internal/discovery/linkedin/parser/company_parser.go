package parser

import (
	"regexp"
	"strings"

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

func ParseCompany(page types.RawPage) *CompanyEntity {
	html := page.HTML
	url := page.URL
	lowURL := strings.ToLower(url)

	// Check if this is a mock page comment
	if strings.Contains(html, "<!-- MOCK COMPANY PAGE") {
		return getMockCompanyEntity(lowURL)
	}

	// Parsing actual HTML details via standard meta/title extractors
	title := extractRegex(html, `<title>([^<]+)</title>`)
	name := title
	if idx := strings.Index(name, "|"); idx >= 0 {
		name = name[:idx]
	}
	if idx := strings.Index(name, "-"); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimSpace(name)

	description := extractRegex(html, `<meta name="description" content="([^"]+)"`)
	if description == "" {
		description = extractRegex(html, `<p class="[^"]*about[^"]*">([^<]+)</p>`)
	}

	website := extractRegex(html, `href="([^"]+)"[^>]*>Visit website`)
	if website == "" {
		website = extractRegex(html, `websiteDomain":"([^"]+)"`)
	}

	industry := extractRegex(html, `industry":"([^"]+)"`)
	employees := extractRegex(html, `staffCountRange":{"start":\d+,"end":\d+}`)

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
	}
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
