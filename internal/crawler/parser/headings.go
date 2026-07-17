package parser

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// extractHeadings returns all h1-h6 elements in DOM order, preserving their
// level, trimmed text content, and id attribute (anchor).
func extractHeadings(doc *goquery.Document) []types.Heading {
	var headings []types.Heading
	doc.Find("h1, h2, h3, h4, h5, h6").Each(func(_ int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		if text == "" {
			return
		}
		level := headingLevel(goquery.NodeName(s))
		anchor, _ := s.Attr("id")
		headings = append(headings, types.Heading{
			Level:  level,
			Text:   text,
			Anchor: anchor,
		})
	})
	return headings
}

// headingLevel converts an HTML tag name ("h1"..."h6") to its numeric level.
func headingLevel(tagName string) int {
	switch tagName {
	case "h1":
		return 1
	case "h2":
		return 2
	case "h3":
		return 3
	case "h4":
		return 4
	case "h5":
		return 5
	case "h6":
		return 6
	}
	return 0
}

// firstH1 returns the text of the first h1 element, or empty string.
func firstH1(doc *goquery.Document) string {
	return strings.TrimSpace(doc.Find("h1").First().Text())
}

// nearestHeadingContext walks the DOM tree starting from sel upward and
// backward to find the nearest preceding heading element. Returns an
// EvidenceAnchor with heading context populated.
//
// This is used to attach context to links and other extracted content,
// answering the question: "under which heading did this appear?"
func nearestHeadingContext(sel *goquery.Selection, pageURL string, pageType types.PageType) types.EvidenceAnchor {
	anchor := types.EvidenceAnchor{
		PageURL:  pageURL,
		PageType: pageType,
	}

	// Strategy: walk siblings and parent's siblings backward to find a heading.
	current := sel
	for current != nil && current.Length() > 0 {
		// Check all preceding siblings at current level
		prevSibling := current.Prev()
		for prevSibling.Length() > 0 {
			node := prevSibling
			tagName := goquery.NodeName(node)
			if isHeadingTag(tagName) {
				text := strings.TrimSpace(node.Text())
				id, _ := node.Attr("id")
				if text != "" {
					anchor.NearestHeading = text
					anchor.HeadingLevel = headingLevel(tagName)
					anchor.HeadingAnchor = id
					return anchor
				}
			}
			// Also check last child if it's a heading (e.g., heading inside a div sibling)
			lastChild := prevSibling.Children().Last()
			if lastChild.Length() > 0 && isHeadingTag(goquery.NodeName(lastChild)) {
				text := strings.TrimSpace(lastChild.Text())
				id, _ := lastChild.Attr("id")
				if text != "" {
					anchor.NearestHeading = text
					anchor.HeadingLevel = headingLevel(goquery.NodeName(lastChild))
					anchor.HeadingAnchor = id
					return anchor
				}
			}
			prevSibling = prevSibling.Prev()
		}
		// Move up to the parent
		parent := current.Parent()
		if parent.Length() == 0 {
			break
		}
		// Check if parent itself is a heading
		pTag := goquery.NodeName(parent)
		if isHeadingTag(pTag) {
			text := strings.TrimSpace(parent.Text())
			id, _ := parent.Attr("id")
			if text != "" {
				anchor.NearestHeading = text
				anchor.HeadingLevel = headingLevel(pTag)
				anchor.HeadingAnchor = id
				return anchor
			}
		}
		current = parent
	}
	return anchor
}

// isHeadingTag returns true for h1-h6 tag names.
func isHeadingTag(tagName string) bool {
	switch tagName {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}
