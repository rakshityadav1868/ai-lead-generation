package loader

import (
	"sort"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// pageTypePriority maps page types to priority scores. Higher values mean the
// page should be processed first. These are deterministic, hard-coded weights
// that reflect the relative business-intelligence value of each page type.
var pageTypePriority = map[types.PageType]int{
	types.PageTypeHomepage:     100,
	types.PageTypePricing:      95,
	types.PageTypeFeatures:     90,
	types.PageTypeAbout:        85,
	types.PageTypeCustomers:    80,
	types.PageTypeCaseStudies:  80,
	types.PageTypeIntegrations: 75,
	types.PageTypeEnterprise:   70,
	types.PageTypeDocs:         60,
	types.PageTypeAPIDocs:      60,
	types.PageTypeSecurity:     50,
	types.PageTypeCompliance:   50,
	types.PageTypeChangelog:    45,
	types.PageTypeBlog:         40,
	types.PageTypeBlogPost:     35,
	types.PageTypeCareer:       30,
	types.PageTypeFAQ:          25,
	types.PageTypeResources:    20,
	types.PageTypeContact:      15,
	types.PageTypeTerms:        10,
	types.PageTypePrivacy:      10,
	types.PageTypeUnknown:      5,
}

// Rank scores and sorts CrawlResults by business-intelligence value.
// The ranking combines page type priority with the crawler's importance score
// and content quality metrics.
func Rank(pages []types.CrawlResult) []RankedPage {
	ranked := make([]RankedPage, 0, len(pages))

	for _, p := range pages {
		rank := computeRank(p)
		tokens := estimateTokens(p)
		ranked = append(ranked, RankedPage{
			Result:          p,
			Rank:            rank,
			EstimatedTokens: tokens,
		})
	}

	// Sort descending by rank.
	sort.Slice(ranked, func(i, j int) bool {
		return ranked[i].Rank > ranked[j].Rank
	})

	return ranked
}

// computeRank calculates a composite rank from page type priority, the
// crawler's importance score, and content quality signals.
func computeRank(p types.CrawlResult) int {
	// Page type contribution (0-100).
	typePriority := pageTypePriority[p.PageType]

	// Crawler importance score (0-100).
	importanceScore := p.ImportanceScore.Score

	// Content quality bonus (0-20).
	qualityBonus := 0
	if p.QualityMetrics.WordCount > 200 {
		qualityBonus += 5
	}
	if p.QualityMetrics.HeadingCount > 3 {
		qualityBonus += 5
	}
	if p.QualityMetrics.ListItemCount > 5 {
		qualityBonus += 5
	}
	if p.QualityMetrics.TableCount > 0 {
		qualityBonus += 5
	}

	// Weighted combination: 50% type + 30% importance + 20% quality.
	return (typePriority*50 + importanceScore*30 + qualityBonus*20) / 100
}

// estimateTokens returns an approximate token count for the page's text content.
// Uses the standard heuristic of ~4 characters per token.
func estimateTokens(p types.CrawlResult) int {
	content := p.Markdown
	if content == "" {
		content = p.CleanedHTML
	}
	if len(content) == 0 {
		return 0
	}
	return len(content) / 4
}
