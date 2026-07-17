package parser

import (
	"net"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// getRegisteredDomain extracts the base registered domain (e.g. "usekairo.in"
// from "app.usekairo.in" or "company.co.uk" from "www.company.co.uk").
func getRegisteredDomain(host string) string {
	host = strings.ToLower(host)
	// Strip port if present
	if idx := strings.LastIndex(host, ":"); idx >= 0 {
		host = host[:idx]
	}

	// If it's a raw IP address, return it as-is
	if ip := net.ParseIP(host); ip != nil {
		return host
	}

	parts := strings.Split(host, ".")
	n := len(parts)
	if n <= 2 {
		return host
	}

	// List of common double-segment public suffixes (ccTLD second level domains)
	// e.g. co.uk, com.au, co.in, org.in, net.in
	ccTLDSuffixes := map[string]bool{
		"co.uk":   true,
		"org.uk":  true,
		"me.uk":   true,
		"ltd.uk":  true,
		"plc.uk":  true,
		"com.au":  true,
		"net.au":  true,
		"org.au":  true,
		"co.in":   true,
		"net.in":  true,
		"org.in":  true,
		"gen.in":  true,
		"firm.in": true,
		"ind.in":  true,
		"com.br":  true,
		"co.jp":   true,
		"or.jp":   true,
		"ne.jp":   true,
		"com.sg":  true,
		"org.sg":  true,
		"com.my":  true,
		"co.za":   true,
		"org.za":  true,
	}

	// Check the last two parts
	lastTwo := parts[n-2] + "." + parts[n-1]
	if ccTLDSuffixes[lastTwo] {
		if n >= 3 {
			return parts[n-3] + "." + lastTwo
		}
	}

	// Default: return last two parts
	return lastTwo
}

// isSameHost compares two host strings by their registered domain.
func isSameHost(a, b string) bool {
	return getRegisteredDomain(a) == getRegisteredDomain(b)
}

// extractLinks extracts all hyperlinks from the document, separating them
// into internal and external links. Internal links carry an EvidenceAnchor
// recording where on the source page the link appeared.
func extractLinks(
	doc *goquery.Document,
	pageURL string,
	pageType types.PageType,
	baseHost string,
) (internal []types.InternalLink, external []string) {
	base, err := url.Parse(pageURL)
	if err != nil {
		return
	}

	seen := make(map[string]struct{})

	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if !exists || href == "" {
			return
		}

		// Skip non-navigational links
		href = strings.TrimSpace(href)
		if strings.HasPrefix(href, "#") ||
			strings.HasPrefix(href, "mailto:") ||
			strings.HasPrefix(href, "tel:") ||
			strings.HasPrefix(href, "javascript:") {
			return
		}

		// Resolve against base
		target, err := url.Parse(href)
		if err != nil {
			return
		}
		resolved := base.ResolveReference(target)
		resolved.Fragment = "" // strip fragment

		targetStr := resolved.String()

		// Deduplicate
		if _, ok := seen[targetStr]; ok {
			return
		}
		seen[targetStr] = struct{}{}

		anchorText := strings.TrimSpace(s.Text())

		// Check if same domain
		if isSameHost(resolved.Host, baseHost) {
			// Internal link - attach evidence anchor
			evCtx := nearestHeadingContext(s, pageURL, pageType)
			internal = append(internal, types.InternalLink{
				TargetURL:  targetStr,
				AnchorText: anchorText,
				Source:     evCtx,
			})
		} else if resolved.Host != "" {
			// External link - just record the URL
			external = append(external, targetStr)
		}
	})

	return
}

// extractNavigationLabels returns the visible text labels from all <nav> elements.
func extractNavigationLabels(doc *goquery.Document) []string {
	var labels []string
	seen := make(map[string]struct{})
	doc.Find("nav").Each(func(_ int, nav *goquery.Selection) {
		nav.Find("a").Each(func(_ int, a *goquery.Selection) {
			text := strings.TrimSpace(a.Text())
			if text == "" {
				return
			}
			if _, ok := seen[text]; !ok {
				seen[text] = struct{}{}
				labels = append(labels, text)
			}
		})
	})
	return labels
}

// ExtractNavigationURLs extracts all href destination URLs within navigation components.
func ExtractNavigationURLs(doc *goquery.Document, pageURL string, baseHost string) []string {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	var urls []string
	seen := make(map[string]struct{})
	// Query <nav>, <header>, and [role="navigation"] elements
	doc.Find("nav a[href], header a[href], [role='navigation'] a[href]").Each(func(_ int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if !exists || href == "" {
			return
		}
		href = strings.TrimSpace(href)
		if strings.HasPrefix(href, "#") ||
			strings.HasPrefix(href, "mailto:") ||
			strings.HasPrefix(href, "tel:") ||
			strings.HasPrefix(href, "javascript:") {
			return
		}
		target, err := url.Parse(href)
		if err != nil {
			return
		}
		resolved := base.ResolveReference(target)
		resolved.Fragment = ""
		resolvedStr := resolved.String()

		if isSameHost(resolved.Host, baseHost) {
			if _, ok := seen[resolvedStr]; !ok {
				seen[resolvedStr] = struct{}{}
				urls = append(urls, resolvedStr)
			}
		}
	})
	return urls
}

// ExtractNavigationHierarchy parses and builds the nested navigation menu of the website.
func ExtractNavigationHierarchy(doc *goquery.Document, pageURL string, baseHost string) []types.NavigationNode {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}

	var roots []types.NavigationNode
	seen := make(map[string]struct{})

	// Search under nav, header, or [role="navigation"]
	doc.Find("nav, header, [role='navigation']").Each(func(_ int, nav *goquery.Selection) {
		// A common structure is: ul > li (as root items) containing secondary ul > li
		nav.Find("ul > li").Each(func(_ int, li *goquery.Selection) {
			// Ensure it is top-level (relative to this nav/header)
			if li.ParentsFiltered("li").Length() > 0 {
				// Skip nested list items as they are subnodes
				return
			}

			// Get the label/link for this root node
			firstA := li.ChildrenFiltered("a").First()
			var label string
			var nodeURL string

			if firstA.Length() > 0 {
				label = strings.TrimSpace(firstA.Text())
				if href, exists := firstA.Attr("href"); exists {
					nodeURL = resolveURL(base, href, baseHost)
				}
			} else {
				firstSpan := li.ChildrenFiltered("span, button, h1, h2, h3, h4, h5, h6").First()
				if firstSpan.Length() > 0 {
					label = strings.TrimSpace(firstSpan.Text())
				}
			}

			if label == "" {
				// Fall back to first text content
				label = strings.TrimSpace(li.Clone().Children().Remove().End().Text())
			}

			if label == "" {
				return
			}

			// Sub items
			var items []types.NavigationNode
			li.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
				href, exists := a.Attr("href")
				if !exists {
					return
				}
				resolved := resolveURL(base, href, baseHost)
				if resolved == nodeURL || resolved == "" {
					return
				}
				subLabel := strings.TrimSpace(a.Text())
				if subLabel == "" {
					return
				}
				subKey := subLabel + "||" + resolved
				if _, alreadySeen := seen[subKey]; !alreadySeen {
					seen[subKey] = struct{}{}
					items = append(items, types.NavigationNode{
						Label: subLabel,
						URL:   resolved,
					})
				}
			})

			rootKey := label + "||" + nodeURL
			if _, alreadySeen := seen[rootKey]; !alreadySeen {
				seen[rootKey] = struct{}{}
				roots = append(roots, types.NavigationNode{
					Label: label,
					URL:   nodeURL,
					Items: items,
				})
			}
		})
	})

	return roots
}

func resolveURL(base *url.URL, href string, baseHost string) string {
	href = strings.TrimSpace(href)
	if strings.HasPrefix(href, "#") ||
		strings.HasPrefix(href, "mailto:") ||
		strings.HasPrefix(href, "tel:") ||
		strings.HasPrefix(href, "javascript:") {
		return ""
	}
	target, err := url.Parse(href)
	if err != nil {
		return ""
	}
	resolved := base.ResolveReference(target)
	resolved.Fragment = ""
	if isSameHost(resolved.Host, baseHost) {
		return resolved.String()
	}
	return ""
}

// extractFooterLinks returns all link texts and hrefs from <footer> elements.
func extractFooterLinks(doc *goquery.Document) []string {
	var links []string
	seen := make(map[string]struct{})
	doc.Find("footer").Each(func(_ int, footer *goquery.Selection) {
		footer.Find("a").Each(func(_ int, a *goquery.Selection) {
			text := strings.TrimSpace(a.Text())
			if text == "" {
				return
			}
			if _, ok := seen[text]; !ok {
				seen[text] = struct{}{}
				links = append(links, text)
			}
		})
	})
	return links
}

// extractButtonTexts returns the visible text of all <button> and [role=button] elements.
func extractButtonTexts(doc *goquery.Document) []string {
	var texts []string
	seen := make(map[string]struct{})
	doc.Find(`button, [role="button"], input[type="button"], input[type="submit"]`).Each(func(_ int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		if text == "" {
			// For input elements, check value attribute
			if val, exists := s.Attr("value"); exists {
				text = strings.TrimSpace(val)
			}
		}
		if text == "" {
			return
		}
		if _, ok := seen[text]; !ok {
			seen[text] = struct{}{}
			texts = append(texts, text)
		}
	})
	return texts
}

// extractALTTexts returns alt attribute values from all <img> elements.
func extractALTTexts(doc *goquery.Document) []string {
	var alts []string
	seen := make(map[string]struct{})
	doc.Find("img[alt]").Each(func(_ int, s *goquery.Selection) {
		alt, _ := s.Attr("alt")
		alt = strings.TrimSpace(alt)
		if alt == "" {
			return
		}
		if _, ok := seen[alt]; !ok {
			seen[alt] = struct{}{}
			alts = append(alts, alt)
		}
	})
	return alts
}

