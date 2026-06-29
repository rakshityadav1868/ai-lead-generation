package cleaner

import (
	"bytes"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// CleanResult is returned by the Cleaner after processing a body HTML string.
type CleanResult struct {
	// CleanedHTML is the serialized HTML of the document after all noise
	// removal rules have been applied. This is passed to the markdown converter.
	CleanedHTML string
	// RemovedElements is the total count of DOM nodes removed during cleaning.
	// Used for logging and debugging.
	RemovedElements int
}

// Cleaner is the interface for removing noise from parsed HTML.
type Cleaner interface {
	// Clean takes the raw body HTML of a page, applies all noise-removal rules,
	// and returns the cleaned HTML along with removal statistics.
	Clean(bodyHTML string) (CleanResult, error)
}

// DOMCleaner implements Cleaner using goquery for DOM-based noise removal.
// DOM-based cleaning is preferred over string manipulation because it is
// deterministic, handles nested structures correctly, and cannot accidentally
// break valid HTML.
type DOMCleaner struct{}

// New creates a new DOMCleaner.
func New() *DOMCleaner {
	return &DOMCleaner{}
}

// Clean parses the bodyHTML into a DOM, applies all cleaning rules in order,
// and serializes the result back to HTML.
func (c *DOMCleaner) Clean(bodyHTML string) (CleanResult, error) {
	// Wrap body HTML in a minimal document so goquery can parse it reliably
	wrapped := "<html><body>" + bodyHTML + "</body></html>"
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(wrapped))
	if err != nil {
		return CleanResult{}, err
	}

	// Apply all cleaning rules
	removed := applyRules(doc)

	// Serialize the cleaned body back to HTML
	var buf bytes.Buffer
	body := doc.Find("body")
	body.Children().Each(func(_ int, s *goquery.Selection) {
		if s.Nodes == nil || len(s.Nodes) == 0 {
			return
		}
		if err := html.Render(&buf, s.Nodes[0]); err == nil {
			buf.WriteString("\n")
		}
	})

	return CleanResult{
		CleanedHTML:     buf.String(),
		RemovedElements: removed,
	}, nil
}
