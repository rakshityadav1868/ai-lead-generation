package cleaner

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// cleaningRule defines a single DOM cleanup step.
type cleaningRule struct {
	// name is a human-readable identifier used in logging.
	name string
	// selector is a CSS selector that identifies elements to remove.
	selector string
	// condition is an optional function that must return true for removal.
	// If nil, all matching elements are removed unconditionally.
	condition func(*goquery.Selection) bool
}

// coreRules contains all DOM cleaning operations applied in order.
// Rules that run earlier affect the DOM seen by later rules.
var coreRules = []cleaningRule{
	// 1. Remove entire navigation blocks
	{
		name:     "nav_elements",
		selector: "nav, [role='navigation']",
	},
	// 2. Remove site headers (not content h1-h6, those are preserved)
	{
		name:     "site_header",
		selector: "header:not(article header):not(section header)",
	},
	// 3. Remove site footers
	{
		name:     "site_footer",
		selector: "footer",
	},
	// 4. Remove all script elements
	{
		name:     "scripts",
		selector: "script",
	},
	// 5. Remove all style elements
	{
		name:     "styles",
		selector: "style",
	},
	// 6. Remove noscript fallbacks
	{
		name:     "noscript",
		selector: "noscript",
	},
	// 7. Remove iframes (tracking pixels, embeds)
	{
		name:     "iframes",
		selector: "iframe",
	},
	// 8. Remove cookie consent banners
	{
		name:     "cookie_banners",
		selector: "[class*='cookie'], [id*='cookie'], [class*='consent'], [id*='consent'], [class*='gdpr'], [id*='gdpr'], [class*='privacy-banner'], [class*='cookie-banner']",
	},
	// 9. Remove announcement/notification bars
	{
		name:     "announcement_bars",
		selector: "[class*='announcement'], [class*='notice-bar'], [class*='banner-top'], [id*='announcement'], [class*='alert-bar']",
	},
	// 10. Remove advertisement containers
	{
		name:     "advertisements",
		selector: "[class*='advert'], [id*='advert'], [class*='-ad-'], [data-ad], [class*='advertisement'], [id*='advertisement'], .ad, #ad",
	},
	// 11. Remove elements explicitly hidden from screen readers
	{
		name:     "aria_hidden",
		selector: "[aria-hidden='true']",
		condition: func(s *goquery.Selection) bool {
			// Only remove if it has no meaningful text (some aria-hidden elements
			// are decorative and safe to remove; others wrap important content)
			return strings.TrimSpace(s.Text()) == ""
		},
	},
	// 12. Remove display:none elements with no content
	{
		name:     "display_none_empty",
		selector: "[style*='display:none'], [style*='display: none']",
		condition: func(s *goquery.Selection) bool {
			return strings.TrimSpace(s.Text()) == ""
		},
	},
	// 13. Remove the [hidden] attribute elements
	{
		name:     "html_hidden",
		selector: "[hidden]",
		condition: func(s *goquery.Selection) bool {
			return strings.TrimSpace(s.Text()) == ""
		},
	},
	// 14. Remove social share buttons
	{
		name:     "share_buttons",
		selector: "[class*='share-button'], [class*='social-share'], [class*='share-widget']",
	},
	// 15. Remove chat widgets
	{
		name:     "chat_widgets",
		selector: "[id*='intercom'], [id*='drift'], [id*='hubspot-messages'], [class*='chat-widget']",
	},
}

// applyRules executes all cleaning rules against a goquery document.
// Returns the total number of removed DOM nodes.
func applyRules(doc *goquery.Document) int {
	removed := 0
	for _, rule := range coreRules {
		doc.Find(rule.selector).Each(func(_ int, s *goquery.Selection) {
			if rule.condition != nil && !rule.condition(s) {
				return
			}
			s.Remove()
			removed++
		})
	}
	return removed
}
