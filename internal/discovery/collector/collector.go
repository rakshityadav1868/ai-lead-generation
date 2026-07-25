package collector

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type CompanyMetadata struct {
	Name                string   `json:"name"`
	LinkedInURL         string   `json:"linkedin_url"`
	Website             string   `json:"website"`
	About               string   `json:"about"`
	Description         string   `json:"description"`
	Industry            string   `json:"industry"`
	EmployeeCount       string   `json:"employee_count"`
	Followers           string   `json:"followers"`
	Headquarters        string   `json:"headquarters"`
	Location            string   `json:"location"`
	Founded             string   `json:"founded"`
	CompanyType         string   `json:"company_type"`
	Specialities        []string `json:"specialities"`
	WebsiteDomain       string   `json:"website_domain"`
	ProfileCompleteness string   `json:"profile_completeness"`
}

type PostMetadata struct {
	PostURL       string    `json:"post_url"`
	Author        string    `json:"author"`
	Publisher     string    `json:"publisher"`
	Company       string    `json:"company"`
	Timestamp     time.Time `json:"timestamp"`
	Text          string    `json:"text"`
	MediaExists   bool      `json:"media_exists"`
	Likes         int       `json:"likes"`
	Comments      int       `json:"comments"`
	Reposts       int       `json:"reposts"`
	Hashtags      []string  `json:"hashtags"`
	Mentions      []string  `json:"mentions"`
	ExternalLinks []string  `json:"external_links"`
}

type Collector struct {
	mock bool
}

func New() *Collector {
	mockEnv := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	return &Collector{
		mock: mockEnv,
	}
}

func (c *Collector) CollectCompany(ctx context.Context, normalizedURL string, searchResult *search.Result) (*CompanyMetadata, error) {
	if c.mock {
		return c.getMockCompany(normalizedURL), nil
	}

	// Live parse using searchResult info
	title := ""
	snippet := ""
	if searchResult != nil {
		title = searchResult.Title
		snippet = searchResult.Snippet
	}

	// Clean company name from title
	name := title
	if idx := strings.Index(name, "|"); idx >= 0 {
		name = name[:idx]
	}
	if idx := strings.Index(name, "-"); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		parts := strings.Split(normalizedURL, "/")
		if len(parts) > 0 {
			name = parts[len(parts)-1]
		}
	}

	// Parse domain/website roughly from title/snippet if any
	website := ""
	websiteDomain := ""
	if strings.Contains(strings.ToLower(snippet), "website:") {
		parts := strings.Split(snippet, "website:")
		if len(parts) > 1 {
			website = strings.TrimSpace(strings.Split(parts[1], " ")[0])
		}
	}
	if website != "" {
		websiteDomain = website
		websiteDomain = strings.TrimPrefix(websiteDomain, "http://")
		websiteDomain = strings.TrimPrefix(websiteDomain, "https://")
		websiteDomain = strings.TrimPrefix(websiteDomain, "www.")
		if idx := strings.Index(websiteDomain, "/"); idx >= 0 {
			websiteDomain = websiteDomain[:idx]
		}
	}

	return &CompanyMetadata{
		Name:                name,
		LinkedInURL:         normalizedURL,
		Website:             website,
		About:               snippet,
		Description:         snippet,
		Industry:            "Unknown",
		EmployeeCount:       "Unknown",
		Followers:           "Unknown",
		Headquarters:        "Unknown",
		Location:            "Unknown",
		Founded:             "Unknown",
		CompanyType:         "Unknown",
		Specialities:        nil,
		WebsiteDomain:       websiteDomain,
		ProfileCompleteness: "Low",
	}, nil
}

func (c *Collector) CollectPost(ctx context.Context, normalizedURL string, searchResult *search.Result) (*PostMetadata, error) {
	if c.mock {
		return c.getMockPost(normalizedURL), nil
	}

	title := ""
	snippet := ""
	if searchResult != nil {
		title = searchResult.Title
		snippet = searchResult.Snippet
	}

	author := title
	if idx := strings.Index(author, "on LinkedIn:"); idx >= 0 {
		author = author[:idx]
	}
	author = strings.TrimSpace(author)

	return &PostMetadata{
		PostURL:       normalizedURL,
		Author:        author,
		Publisher:     author,
		Company:       "Unknown",
		Timestamp:     time.Now(),
		Text:          snippet,
		MediaExists:   false,
		Likes:         0,
		Comments:      0,
		Reposts:       0,
		Hashtags:      nil,
		Mentions:      nil,
		ExternalLinks: nil,
	}, nil
}

func (c *Collector) getMockCompany(url string) *CompanyMetadata {
	low := strings.ToLower(url)

	if strings.Contains(low, "clerk") {
		return &CompanyMetadata{
			Name:                "Clerk",
			LinkedInURL:         "https://www.linkedin.com/company/clerk",
			Website:             "https://clerk.com",
			About:               "Developer-First Authentication and User Management Platform",
			Description:         "Clerk is a developer-first authentication platform built for Next.js, React, and modern web frameworks. Complete with prebuilt components, hooks, and APIs to get you up and running.",
			Industry:            "Developer Tools",
			EmployeeCount:       "51-200",
			Followers:           "25000",
			Headquarters:        "San Francisco, CA",
			Location:            "United States",
			Founded:             "2020",
			CompanyType:         "Privately Held",
			Specialities:        []string{"Authentication", "User Management", "Next.js", "React", "Web Development", "Security"},
			WebsiteDomain:       "clerk.com",
			ProfileCompleteness: "High",
		}
	}

	if strings.Contains(low, "framer") {
		return &CompanyMetadata{
			Name:                "Framer",
			LinkedInURL:         "https://www.linkedin.com/company/framer",
			Website:             "https://framer.com",
			About:               "Interactive Design & Website Generation Platform",
			Description:         "Framer is the design tool that does it all. Design your layout and generate production-ready React code instantly. Bring your creative ideas to life without coding constraints.",
			Industry:            "Design Software",
			EmployeeCount:       "11-50",
			Followers:           "30000",
			Headquarters:        "Amsterdam, Netherlands",
			Location:            "Netherlands",
			Founded:             "2014",
			CompanyType:         "Privately Held",
			Specialities:        []string{"Design Tools", "Web Development", "Interactive Prototyping", "React", "Code Generation"},
			WebsiteDomain:       "framer.com",
			ProfileCompleteness: "High",
		}
	}

	if strings.Contains(low, "changedetection") {
		return &CompanyMetadata{
			Name:                "ChangeDetection.io",
			LinkedInURL:         "https://www.linkedin.com/company/changedetection-io",
			Website:             "https://changedetection.io",
			About:               "Open source webpage change monitoring",
			Description:         "ChangeDetection.io is the leading webpage change detection and notification platform. Track price drops, release updates, and policy changes.",
			Industry:            "Software Development",
			EmployeeCount:       "1-10",
			Followers:           "1500",
			Headquarters:        "Berlin, Germany",
			Location:            "Germany",
			Founded:             "2021",
			CompanyType:         "Self-Employed",
			Specialities:        []string{"Web Monitoring", "Alerting", "Page Diffing", "Open Source Software"},
			WebsiteDomain:       "changedetection.io",
			ProfileCompleteness: "Medium",
		}
	}

	if strings.Contains(low, "brandzaha") {
		return &CompanyMetadata{
			Name:                "Brandzaha Creative Agency",
			LinkedInURL:         "https://www.linkedin.com/company/brandzaha-creative-agency",
			Website:             "https://brandzaha.com",
			About:               "Full-service design and marketing agency",
			Description:         "Brandzaha is a boutique marketing and design agency offering tailored creative solutions, logo design, and branding campaigns for regional clients.",
			Industry:            "Marketing & Advertising",
			EmployeeCount:       "1-10",
			Followers:           "800",
			Headquarters:        "New York, NY",
			Location:            "United States",
			Founded:             "2022",
			CompanyType:         "Privately Held",
			Specialities:        []string{"Branding", "Creative Assets", "Outsourcing"},
			WebsiteDomain:       "brandzaha.com",
			ProfileCompleteness: "Medium",
		}
	}

	// Default generic fallback
	return &CompanyMetadata{
		Name:                "Generic LinkedIn Company",
		LinkedInURL:         url,
		Website:             "",
		About:               "LinkedIn company profile placeholder.",
		Description:         "LinkedIn company profile placeholder.",
		Industry:            "Unknown",
		EmployeeCount:       "Unknown",
		Followers:           "Unknown",
		Headquarters:        "Unknown",
		Location:            "Unknown",
		Founded:             "Unknown",
		CompanyType:         "Unknown",
		Specialities:        nil,
		WebsiteDomain:       "",
		ProfileCompleteness: "Low",
	}
}

func (c *Collector) getMockPost(url string) *PostMetadata {
	low := strings.ToLower(url)

	if strings.Contains(low, "figma-migration") {
		return &PostMetadata{
			PostURL:       url,
			Author:        "Design Team Lead",
			Publisher:     "Clerk",
			Company:       "Clerk",
			Timestamp:     time.Date(2026, 6, 30, 10, 0, 0, 0, time.UTC),
			Text:          "Our design team recently completed migrating from Canva to Figma. The scaling limitations and creative bottlenecks in Canva pushed us to switch to Figma.",
			MediaExists:   true,
			Likes:         124,
			Comments:      32,
			Reposts:       8,
			Hashtags:      []string{"Canva", "Figma", "DesignMigration", "UIUX"},
			Mentions:      []string{"Canva", "Figma"},
			ExternalLinks: []string{"https://clerk.com/blog/canva-to-figma-migration"},
		}
	}

	if strings.Contains(low, "regulatory-tracking") {
		return &PostMetadata{
			PostURL:       url,
			Author:        "Alex Trader",
			Publisher:     "Independent",
			Company:       "Unknown",
			Timestamp:     time.Date(2026, 6, 29, 14, 20, 0, 0, time.UTC),
			Text:          "Are there any modern AI-native tools to track regulatory changes and website policy diffs? We are currently using Distill.io and UptimeRobot but the setup is extremely steep.",
			MediaExists:   false,
			Likes:         45,
			Comments:      12,
			Reposts:       3,
			Hashtags:      []string{"Compliance", "RegulatoryChange", "Diffing", "Webmonitoring"},
			Mentions:      []string{"Distill.io", "UptimeRobot"},
			ExternalLinks: nil,
		}
	}

	if strings.Contains(low, "crisis-monitoring") {
		return &PostMetadata{
			PostURL:       url,
			Author:        "Sarah Jenkins",
			Publisher:     "Sarah Jenkins PR",
			Company:       "Sarah Jenkins PR",
			Timestamp:     time.Date(2026, 6, 28, 9, 15, 0, 0, time.UTC),
			Text:          "Comparing brand monitoring tools for PR. Visualping's free tier has a limit of only 2 checks per day. Looking for options with real-time webhooks or Slack notifications.",
			MediaExists:   false,
			Likes:         67,
			Comments:      18,
			Reposts:       2,
			Hashtags:      []string{"PR", "BrandMonitoring", "CrisisManagement", "Visualping"},
			Mentions:      []string{"Visualping"},
			ExternalLinks: nil,
		}
	}

	if strings.Contains(low, "hiring-first-designer") {
		return &PostMetadata{
			PostURL:       url,
			Author:        "Marcus Aurelius",
			Publisher:     "Clerk",
			Company:       "Clerk",
			Timestamp:     time.Date(2026, 7, 1, 8, 0, 0, 0, time.UTC),
			Text:          "We are officially hiring our first product designer at Clerk! If you have experience designing dashboards and SaaS developer interfaces, apply now.",
			MediaExists:   true,
			Likes:         210,
			Comments:      56,
			Reposts:       15,
			Hashtags:      []string{"Hiring", "ProductDesigner", "Clerk", "SaaSDesign"},
			Mentions:      []string{"Clerk"},
			ExternalLinks: []string{"https://clerk.com/careers/product-designer"},
		}
	}

	return &PostMetadata{
		PostURL:       url,
		Author:        "Generic Author",
		Publisher:     "Generic Author",
		Company:       "Unknown",
		Timestamp:     time.Now(),
		Text:          "This is a placeholder generic LinkedIn post.",
		MediaExists:   false,
		Likes:         0,
		Comments:      0,
		Reposts:       0,
		Hashtags:      nil,
		Mentions:      nil,
		ExternalLinks: nil,
	}
}
