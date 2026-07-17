package config

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// PagePriority maps a PageType to a crawl priority score.
// Higher scores cause pages to be crawled before lower-scored pages when
// the MaxPages limit is approached.
type PagePriority map[types.PageType]int

// CrawlProfile encapsulates everything that differs between crawl use cases.
// Multiple profiles share the exact same crawler implementation - only
// priorities, limits, and weights differ.
//
// Future profiles (e.g., CompanyResearch) are defined here so the rest of
// the codebase never needs to change when new profiles are introduced.
type CrawlProfile struct {
	// Name is a machine-readable identifier for this profile.
	Name string
	// Description explains the intended use case for this profile.
	Description string
	// MaxPages is the maximum number of pages to crawl in a single session.
	MaxPages int
	// MaxDepth is the maximum link depth to follow from the root URL.
	MaxDepth int
	// PagePriority defines the crawl priority for each known PageType.
	// PageTypes not listed receive DefaultPriorityScore.
	PagePriority PagePriority
	// DefaultPriorityScore is applied to PageTypeUnknown and any PageType
	// not listed in PagePriority.
	DefaultPriorityScore int
	// ImportancePageTypeWeight is the weight (0.0-1.0) given to the page type
	// priority contribution when computing ImportanceScore.
	// ContentWeight = 1.0 - ImportancePageTypeWeight.
	ImportancePageTypeWeight float64

	// EnableEarlyExit triggers the Business Coverage Complete check.
	EnableEarlyExit bool
	// CoverageThreshold is the percentage of high-value sections needed to exit early (0.0 to 1.0).
	CoverageThreshold float64
	// MaxDuration is the maximum time allowed for the crawl.
	MaxDuration time.Duration
	// PatternLimits specifies max pages allowed for specific URL path prefixes.
	PatternLimits map[string]int
}

// Score returns the priority score for a given PageType according to this profile.
// Falls back to DefaultPriorityScore for unlisted types.
func (p CrawlProfile) Score(pt types.PageType) int {
	if score, ok := p.PagePriority[pt]; ok {
		return score
	}
	return p.DefaultPriorityScore
}

// ProfileBusinessUnderstanding is the default profile used by the Business
// Understanding Engine. It prioritizes commercial and product pages to ensure
// the most valuable content is captured first when the MaxPages limit is hit.
var ProfileBusinessUnderstanding = CrawlProfile{
	Name:        "business_understanding",
	Description: "Optimized for the Business Understanding Engine. Prioritizes pricing, features, customers, and about pages over blog content.",
	MaxPages:    40, // Optimised for 10-30 high-value pages
	MaxDepth:    5,
	PagePriority: PagePriority{
		types.PageTypeHomepage:     950,
		types.PageTypePricing:      900,
		types.PageTypeFeatures:     890,
		types.PageTypeAbout:        880,
		types.PageTypeCustomers:    870,
		types.PageTypeCaseStudies:  865,
		types.PageTypeDocs:         860,
		types.PageTypeAPIDocs:      855,
		types.PageTypeSecurity:     850,
		types.PageTypeCompliance:   845,
		types.PageTypeIntegrations: 840,
		types.PageTypeEnterprise:   830,
		types.PageTypeChangelog:    800,
		types.PageTypeBlog:         200,
		types.PageTypeBlogPost:     190,
		types.PageTypeResources:    180,
		types.PageTypeCareer:       100,
		types.PageTypeFAQ:          80,
		types.PageTypeContact:      50,
		types.PageTypePrivacy:      10,
		types.PageTypeTerms:        10,
	},
	DefaultPriorityScore:     15,
	ImportancePageTypeWeight: 0.70,

	EnableEarlyExit:   true,
	CoverageThreshold: 0.80, // exit early if homepage + pricing + features + about + documentation are found
	MaxDuration:       2 * time.Minute,
	PatternLimits: map[string]int{
		"/blog/":       5, // limit to 5 blog articles
		"/showcases/":  3, // limit showcases to 3
		"/templates/":  3, // limit templates to 3
		"/tools/":      3, // limit tools to 3
		"/tags/":       0, // skip completely
		"/category/":   0, // skip completely
		"/categories/": 0, // skip completely
		"/archive/":    0, // skip completely
	},
}

// ProfileCompanyResearch is used by the Research Engine when researching
// candidate companies. It prioritizes growth signals (careers, blog, changelog)
// over commercial pages that were already assessed by the Business Understanding Engine.
var ProfileCompanyResearch = CrawlProfile{
	Name:        "company_research",
	Description: "Optimized for the Research Engine. Prioritizes growth signals: careers, blog, changelog, and case studies.",
	MaxPages:    100,
	MaxDepth:    4,
	PagePriority: PagePriority{
		types.PageTypeCareer:       100,
		types.PageTypeBlog:         90,
		types.PageTypeBlogPost:     88,
		types.PageTypeChangelog:    85,
		types.PageTypeCustomers:    80,
		types.PageTypeCaseStudies:  75,
		types.PageTypePricing:      70,
		types.PageTypeAbout:        65,
		types.PageTypeFeatures:     60,
		types.PageTypeIntegrations: 55,
		types.PageTypeSecurity:     50,
		types.PageTypeDocs:         40,
		types.PageTypeResources:    30,
		types.PageTypeFAQ:          20,
		types.PageTypeContact:      15,
		types.PageTypePrivacy:      10,
		types.PageTypeTerms:        10,
	},
	DefaultPriorityScore:     15,
	ImportancePageTypeWeight: 0.65,
}
