package loader

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// PageBatch groups related pages for batch processing by extractors.
type PageBatch struct {
	// ID is the sequential batch number.
	ID int `json:"id"`
	// Label describes the batch category.
	Label string `json:"label"`
	// Pages contains the ranked pages in this batch.
	Pages []RankedPage `json:"pages"`
}

// batchConfig maps page types to batch labels.
var batchAssignment = map[types.PageType]string{
	types.PageTypeHomepage:     "core",
	types.PageTypeAbout:        "core",
	types.PageTypePricing:      "core",
	types.PageTypeFeatures:     "technical",
	types.PageTypeEnterprise:   "technical",
	types.PageTypeDocs:         "technical",
	types.PageTypeAPIDocs:      "technical",
	types.PageTypeIntegrations: "technical",
	types.PageTypeCustomers:    "content",
	types.PageTypeCaseStudies:  "content",
	types.PageTypeBlog:         "content",
	types.PageTypeBlogPost:     "content",
	types.PageTypeChangelog:    "content",
	types.PageTypeSecurity:     "supplementary",
	types.PageTypeCompliance:   "supplementary",
	types.PageTypeCareer:       "supplementary",
	types.PageTypeFAQ:          "supplementary",
	types.PageTypeResources:    "supplementary",
	types.PageTypeContact:      "supplementary",
	types.PageTypeTerms:        "supplementary",
	types.PageTypePrivacy:      "supplementary",
	types.PageTypeUnknown:      "supplementary",
}

// batchOrder defines the processing order of batches.
var batchOrder = []string{"core", "technical", "content", "supplementary"}

// CreateBatches groups ranked pages into processing batches. Pages are assigned
// to batches by their page type. Batches are returned in a fixed processing
// order: core → technical → content → supplementary.
func CreateBatches(pages []RankedPage) []PageBatch {
	groups := make(map[string][]RankedPage)
	for _, p := range pages {
		label := batchAssignment[p.Result.PageType]
		if label == "" {
			label = "supplementary"
		}
		groups[label] = append(groups[label], p)
	}

	var batches []PageBatch
	id := 1
	for _, label := range batchOrder {
		if pgs, ok := groups[label]; ok && len(pgs) > 0 {
			batches = append(batches, PageBatch{
				ID:    id,
				Label: label,
				Pages: pgs,
			})
			id++
		}
	}

	return batches
}
