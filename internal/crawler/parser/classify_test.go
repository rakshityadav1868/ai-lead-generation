package parser

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

func TestClassifyPage(t *testing.T) {
	tests := []struct {
		urlPath  string
		h1       string
		expected types.PageType
	}{
		{"/", "", types.PageTypeHomepage},
		{"/pricing", "", types.PageTypePricing},
		{"/pricing/plans", "", types.PageTypePricing},
		{"/features/payments", "", types.PageTypeFeatures},
		{"/solutions/saas", "", types.PageTypeCustomers},
		{"/customers/stories", "", types.PageTypeCustomers},
		{"/case-studies/zoom", "", types.PageTypeCaseStudies},
		{"/about/company", "", types.PageTypeAbout},
		{"/security/compliance", "", types.PageTypeSecurity},
		{"/compliance/soc2", "", types.PageTypeCompliance},
		{"/integrations/slack", "", types.PageTypeIntegrations},
		{"/blog", "", types.PageTypeBlog},
		{"/blog/introducing-new-feature", "", types.PageTypeBlogPost},
		{"/careers/jobs", "", types.PageTypeCareer},
		{"/faq", "", types.PageTypeFAQ},
		{"/contact-sales", "", types.PageTypeContact},
		{"/terms/service", "", types.PageTypeTerms},
		{"/privacy/policy", "", types.PageTypePrivacy},
		{"/resources/whitepapers", "", types.PageTypeResources},
		// fallback to h1
		{"/random-path", "Our Pricing Plans", types.PageTypePricing},
		{"/random-path", "About Stripe", types.PageTypeAbout},
		{"/random-path", "F.A.Q.", types.PageTypeFAQ},
		{"/random-path", "Some Unknown Title", types.PageTypeUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.urlPath+"_"+tt.h1, func(t *testing.T) {
			got := ClassifyPage(tt.urlPath, tt.h1)
			if got != tt.expected {
				t.Errorf("ClassifyPage(%q, %q) = %q, want %q", tt.urlPath, tt.h1, got, tt.expected)
			}
		})
	}
}
