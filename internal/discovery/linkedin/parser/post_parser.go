package parser

import (
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type PostEntity struct {
	URL           string    `json:"url"`
	Publisher     string    `json:"publisher"`
	Company       string    `json:"company"`
	Timestamp     time.Time `json:"timestamp"`
	PostText      string    `json:"post_text"`
	Media         bool      `json:"media"`
	Likes         int       `json:"likes"`
	Comments      int       `json:"comments"`
	Reposts       int       `json:"reposts"`
	Mentions      []string  `json:"mentions"`
	ExternalLinks []string  `json:"external_links"`
}

func ParsePost(page types.RawPage) *PostEntity {
	html := page.HTML
	url := page.URL
	lowURL := strings.ToLower(url)

	if strings.Contains(html, "<!-- MOCK POST PAGE") {
		return getMockPostEntity(lowURL)
	}

	// Parsing actual HTML details via basic string scanning and regex
	title := extractRegex(html, `<title>([^<]+)</title>`)
	publisher := title
	if publisher == "Post | LinkedIn" || publisher == "" {
		ogTitle := extractRegex(html, `<meta property="og:title" content="([^"]+)"`)
		if ogTitle != "" {
			publisher = ogTitle
		}
	}
	if idx := strings.Index(publisher, "on LinkedIn:"); idx >= 0 {
		publisher = publisher[:idx]
	}
	publisher = strings.TrimSpace(publisher)

	text := extractRegex(html, `<meta name="description" content="([^"]+)"`)
	if text == "" {
		text = extractRegex(html, `<p class="[^"]*text[^"]*">([^<]+)</p>`)
	}

	return &PostEntity{
		URL:           url,
		Publisher:     publisher,
		Company:       "Unknown",
		Timestamp:     time.Now(),
		PostText:      text,
		Media:         false,
		Likes:         0,
		Comments:      0,
		Reposts:       0,
		Mentions:      nil,
		ExternalLinks: nil,
	}
}

func getMockPostEntity(url string) *PostEntity {
	if strings.Contains(url, "figma-migration") {
		return &PostEntity{
			URL:           url,
			Publisher:     "Clerk Design Team",
			Company:       "Clerk",
			Timestamp:     time.Date(2026, 6, 30, 10, 0, 0, 0, time.UTC),
			PostText:      "Our design team recently completed migrating from Canva to Figma. The scaling limitations and creative bottlenecks in Canva pushed us to switch to Figma.",
			Media:         true,
			Likes:         124,
			Comments:      32,
			Reposts:       8,
			Mentions:      []string{"Canva", "Figma"},
			ExternalLinks: []string{"https://clerk.com/blog/canva-to-figma-migration"},
		}
	}

	if strings.Contains(url, "regulatory-tracking") {
		return &PostEntity{
			URL:           url,
			Publisher:     "Alex Trader",
			Company:       "Unknown",
			Timestamp:     time.Date(2026, 6, 29, 14, 20, 0, 0, time.UTC),
			PostText:      "Are there any modern AI-native tools to track regulatory changes and website policy diffs? We are currently using Distill.io and UptimeRobot but the setup is extremely steep.",
			Media:         false,
			Likes:         45,
			Comments:      12,
			Reposts:       3,
			Mentions:      []string{"Distill.io", "UptimeRobot"},
			ExternalLinks: nil,
		}
	}

	if strings.Contains(url, "crisis-monitoring") {
		return &PostEntity{
			URL:           url,
			Publisher:     "Sarah Jenkins",
			Company:       "Sarah Jenkins PR",
			Timestamp:     time.Date(2026, 6, 28, 9, 15, 0, 0, time.UTC),
			PostText:      "Comparing brand monitoring tools for PR. Visualping's free tier has a limit of only 2 checks per day. Looking for options with real-time webhooks or Slack notifications.",
			Media:         false,
			Likes:         67,
			Comments:      18,
			Reposts:       2,
			Mentions:      []string{"Visualping"},
			ExternalLinks: nil,
		}
	}

	if strings.Contains(url, "hiring-first-designer") {
		return &PostEntity{
			URL:           url,
			Publisher:     "Marcus Aurelius",
			Company:       "Clerk",
			Timestamp:     time.Date(2026, 7, 1, 8, 0, 0, 0, time.UTC),
			PostText:      "We are officially hiring our first product designer at Clerk! If you have experience designing dashboards and SaaS developer interfaces, apply now.",
			Media:         true,
			Likes:         210,
			Comments:      56,
			Reposts:       15,
			Mentions:      []string{"Clerk"},
			ExternalLinks: []string{"https://clerk.com/careers/product-designer"},
		}
	}

	return &PostEntity{
		URL:           url,
		Publisher:     "Generic Author",
		Company:       "Unknown",
		Timestamp:     time.Now(),
		PostText:      "Placeholder generic LinkedIn post HTML parsing.",
		Media:         false,
		Likes:         0,
		Comments:      0,
		Reposts:       0,
		Mentions:      nil,
		ExternalLinks: nil,
	}
}
