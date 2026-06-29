package parser

import (
	"bytes"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// Parser is the interface for extracting structured content from a raw HTML page.
// It produces a ParsedPage that is passed to the cleaner and markdown converter.
type Parser interface {
	Parse(raw types.RawPage) (types.ParsedPage, error)
}

// HTMLParser implements Parser using goquery for DOM-based extraction.
type HTMLParser struct {
	profile  config.CrawlProfile
	baseHost string
}

// New creates a new HTMLParser for the given profile and base host.
func New(profile config.CrawlProfile, baseHost string) *HTMLParser {
	return &HTMLParser{
		profile:  profile,
		baseHost: baseHost,
	}
}

// Parse extracts all structured content from a RawPage.
// It does not perform any cleaning or Markdown conversion — those are handled
// by the cleaner and markdown packages respectively.
func (p *HTMLParser) Parse(raw types.RawPage) (types.ParsedPage, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(raw.RawHTML))
	if err != nil {
		return types.ParsedPage{}, err
	}

	// Extract URL path for classification
	parsed, _ := url.Parse(raw.URL)
	urlPath := ""
	if parsed != nil {
		urlPath = parsed.Path
	}

	// Extract headings first (needed for classification fallback and evidence anchors)
	headings := extractHeadings(doc)
	h1Text := ""
	if len(headings) > 0 && headings[0].Level == 1 {
		h1Text = headings[0].Text
	}

	// Classify page type
	pageType := ClassifyPage(urlPath, h1Text)

	// Extract metadata
	metadata := extractMetadata(doc, raw.URL, raw.Headers)

	// Extract links
	internalLinks, externalLinks := extractLinks(doc, raw.URL, pageType, p.baseHost)

	// Extract navigation, footer, buttons
	navLabels := extractNavigationLabels(doc)
	navURLs := ExtractNavigationURLs(doc, raw.URL, p.baseHost)
	navHierarchy := ExtractNavigationHierarchy(doc, raw.URL, p.baseHost)
	metadata.NavigationHierarchy = navHierarchy
	footerLinks := extractFooterLinks(doc)
	buttonTexts := extractButtonTexts(doc)
	altTexts := extractALTTexts(doc)

	// Extract body HTML for cleaner
	bodyHTML, _ := doc.Find("body").Html()
	if bodyHTML == "" {
		// Fall back to full document if no body tag
		fullHTML, _ := doc.Html()
		bodyHTML = fullHTML
	}

	// Compute quality metrics (before cleaning, on full content)
	metrics := computeQualityMetrics(doc, len(internalLinks), len(externalLinks))

	// Compute importance score
	importance := computeImportanceScore(pageType, metrics, p.profile)

	return types.ParsedPage{
		URL:              raw.URL,
		PageType:         pageType,
		Metadata:         metadata,
		Headings:         headings,
		BodyHTML:         strings.TrimSpace(bodyHTML),
		InternalLinks:    internalLinks,
		ExternalLinks:    deduplicateStrings(externalLinks),
		NavigationLabels: navLabels,
		NavigationURLs:   navURLs,
		FooterLinks:      footerLinks,
		ButtonTexts:      buttonTexts,
		ALTTexts:         altTexts,
		QualityMetrics:   metrics,
		ImportanceScore:  importance,
	}, nil
}

// deduplicateStrings removes duplicate strings while preserving order.
func deduplicateStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}
