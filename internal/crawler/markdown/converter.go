package markdown

import (
	"fmt"
	"strings"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
)

// Converter is the interface for converting cleaned HTML to Markdown.
type Converter interface {
	// Convert takes a cleaned HTML string and returns GitHub Flavored Markdown.
	// The output is optimized for direct LLM consumption without further processing.
	Convert(cleanedHTML string) (string, error)
}

// GFMConverter implements Converter using the html-to-markdown v2 library with
// a post-processing pipeline.
type GFMConverter struct{}

// New creates a new GFMConverter.
func New() (*GFMConverter, error) {
	return &GFMConverter{}, nil
}

// Convert converts the given cleaned HTML to post-processed GFM Markdown.
func (c *GFMConverter) Convert(cleanedHTML string) (string, error) {
	if strings.TrimSpace(cleanedHTML) == "" {
		return "", nil
	}

	raw, err := htmltomarkdown.ConvertString(cleanedHTML)
	if err != nil {
		return "", fmt.Errorf("html-to-markdown: %w", err)
	}

	return postProcess(raw), nil
}
