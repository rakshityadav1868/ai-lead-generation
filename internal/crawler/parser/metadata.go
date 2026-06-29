package parser

import (
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// extractMetadata builds a PageMetadata from a parsed goquery Document and
// the raw HTTP headers of the response.
func extractMetadata(doc *goquery.Document, rawURL string, headers map[string]string) types.PageMetadata {
	meta := types.PageMetadata{}

	// Title: <title> tag, fallback to og:title
	meta.Title = strings.TrimSpace(doc.Find("title").First().Text())
	if meta.Title == "" {
		meta.Title = ogMeta(doc, "og:title")
	}

	// Meta description
	meta.Description = metaName(doc, "description")
	if meta.Description == "" {
		meta.Description = ogMeta(doc, "og:description")
	}

	// Canonical URL
	if canon, exists := doc.Find(`link[rel="canonical"]`).First().Attr("href"); exists {
		meta.CanonicalURL = strings.TrimSpace(canon)
	}
	if meta.CanonicalURL == "" {
		meta.CanonicalURL = rawURL
	}

	// Language
	if lang, exists := doc.Find("html").First().Attr("lang"); exists {
		meta.Language = strings.TrimSpace(lang)
	}
	if meta.Language == "" {
		if cl, ok := headers["Content-Language"]; ok {
			meta.Language = strings.TrimSpace(cl)
		}
	}

	// Last-Modified from HTTP header
	if lm, ok := headers["Last-Modified"]; ok && lm != "" {
		if t, err := http.ParseTime(lm); err == nil {
			utc := t.UTC()
			meta.LastModified = &utc
		}
	}
	// Fallback: article:published_time or og:updated_time
	if meta.LastModified == nil {
		for _, prop := range []string{"article:published_time", "article:modified_time", "og:updated_time"} {
			if val := ogMeta(doc, prop); val != "" {
				if t, err := time.Parse(time.RFC3339, val); err == nil {
					utc := t.UTC()
					meta.LastModified = &utc
					break
				}
			}
		}
	}

	// Open Graph
	meta.OGData = extractOGData(doc)

	// Schema.org (raw + shallow parse)
	meta.SchemaOrg = extractSchemaOrg(doc)

	return meta
}

// extractOGData collects all og:* meta properties.
func extractOGData(doc *goquery.Document) types.OpenGraphData {
	og := types.OpenGraphData{}
	og.Title = ogMeta(doc, "og:title")
	og.Description = ogMeta(doc, "og:description")
	og.Image = ogMeta(doc, "og:image")
	og.Type = ogMeta(doc, "og:type")
	og.URL = ogMeta(doc, "og:url")
	og.SiteName = ogMeta(doc, "og:site_name")
	return og
}

// ogMeta returns the content of a <meta property="..."> tag.
func ogMeta(doc *goquery.Document, property string) string {
	val, _ := doc.Find(`meta[property="` + property + `"]`).First().Attr("content")
	return strings.TrimSpace(val)
}

// metaName returns the content of a <meta name="..."> tag.
func metaName(doc *goquery.Document, name string) string {
	val, _ := doc.Find(`meta[name="` + name + `"]`).First().Attr("content")
	return strings.TrimSpace(val)
}
