package parser

import (
	"fmt"
	"math"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// computeQualityMetrics calculates deterministic content quality metrics
// from the parsed document. All values are pure element counts or character
// counts — no semantic weighting is applied.
func computeQualityMetrics(doc *goquery.Document, internalLinks, externalLinks int) types.ContentQualityMetrics {
	m := types.ContentQualityMetrics{}

	// Get the body text for word/char counting (after nav/footer are stripped
	// by the cleaner — but at parse time we use the full body)
	bodyText := strings.TrimSpace(doc.Find("body").Text())
	m.ContentLengthChars = len(bodyText)
	m.WordCount = len(strings.Fields(bodyText))

	// Heading count (h1–h6)
	m.HeadingCount = doc.Find("h1, h2, h3, h4, h5, h6").Length()

	// Paragraph count (non-empty <p> elements)
	doc.Find("p").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) != "" {
			m.ParagraphCount++
		}
	})

	// List counts
	m.ListCount = doc.Find("ul, ol").Length()
	m.ListItemCount = doc.Find("li").Length()

	// Table count
	m.TableCount = doc.Find("table").Length()

	// Code block count
	m.CodeBlockCount = doc.Find("code, pre").Length()

	// Image alt text count
	doc.Find("img[alt]").Each(func(_ int, s *goquery.Selection) {
		if alt, _ := s.Attr("alt"); strings.TrimSpace(alt) != "" {
			m.ImageAltCount++
		}
	})

	m.InternalLinkCount = internalLinks
	m.ExternalLinkCount = externalLinks

	return m
}

// computeImportanceScore calculates a deterministic importance score (0–100)
// for a page using a weighted combination of page type priority and content quality.
//
// Formula:
//
//	PageTypeScore = profile.Score(pageType)          -- from PagePriority map (0–100)
//	ContentScore  = clamp(heading + para + table + code + length contributions, 0, 100)
//	ImportanceScore = (PageTypeScore * w) + (ContentScore * (1-w))
//
// where w = profile.ImportancePageTypeWeight (default 0.70)
func computeImportanceScore(
	pageType types.PageType,
	metrics types.ContentQualityMetrics,
	profile config.CrawlProfile,
) types.ImportanceScore {
	// Page type contribution (from profile priority map)
	ptScore := profile.Score(pageType)

	// Content quality contribution — deterministic formula
	contentRaw := 0
	contentRaw += min(metrics.HeadingCount*3, 20)     // up to 20 pts from headings
	contentRaw += min(metrics.ParagraphCount*1, 20)   // up to 20 pts from paragraphs
	contentRaw += min(metrics.TableCount*8, 20)        // up to 20 pts from tables
	contentRaw += min(metrics.CodeBlockCount*5, 15)   // up to 15 pts from code blocks
	contentRaw += min(metrics.ListItemCount/2, 10)    // up to 10 pts from list items
	// Length contribution: 1 pt per 200 words, capped at 15
	contentRaw += min(metrics.WordCount/200, 15)
	contentScore := clamp(contentRaw, 0, 100)

	w := profile.ImportancePageTypeWeight
	if w <= 0 || w > 1 {
		w = 0.70
	}
	finalScore := int(math.Round(float64(ptScore)*w + float64(contentScore)*(1-w)))
	finalScore = clamp(finalScore, 0, 100)

	rationale := fmt.Sprintf(
		"PageType=%s(%d) Content=h:%d,p:%d,t:%d,c:%d,words:%d → contentScore=%d → final=%d",
		pageType, ptScore,
		metrics.HeadingCount, metrics.ParagraphCount, metrics.TableCount,
		metrics.CodeBlockCount, metrics.WordCount, contentScore, finalScore,
	)

	return types.ImportanceScore{
		Score:         finalScore,
		PageTypeScore: ptScore,
		ContentScore:  contentScore,
		Rationale:     rationale,
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
