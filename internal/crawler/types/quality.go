package types

// ContentQualityMetrics contains deterministic counts of structural elements
// found in a crawled page's content. These metrics help downstream AI modules
// prioritize which pages to process first and how much weight to give them.
//
// All metrics are pure counts — no semantic weighting or AI inference is applied.
type ContentQualityMetrics struct {
	// ContentLengthChars is the total character count of the cleaned text content.
	ContentLengthChars int `json:"content_length_chars"`
	// WordCount is an approximate word count based on whitespace tokenization.
	WordCount int `json:"word_count"`
	// HeadingCount is the total number of h1–h6 elements.
	HeadingCount int `json:"heading_count"`
	// ParagraphCount is the number of <p> elements with non-empty text content.
	ParagraphCount int `json:"paragraph_count"`
	// ListCount is the number of <ul> or <ol> elements.
	ListCount int `json:"list_count"`
	// ListItemCount is the total number of <li> elements.
	ListItemCount int `json:"list_item_count"`
	// TableCount is the number of <table> elements.
	TableCount int `json:"table_count"`
	// CodeBlockCount is the number of <code> and <pre> elements.
	CodeBlockCount int `json:"code_block_count"`
	// InternalLinkCount is the number of same-domain links on the page.
	InternalLinkCount int `json:"internal_link_count"`
	// ExternalLinkCount is the number of external links on the page.
	ExternalLinkCount int `json:"external_link_count"`
	// ImageAltCount is the number of <img> elements that have an alt attribute.
	ImageAltCount int `json:"image_alt_count"`
}

// ImportanceScore is a deterministic heuristic score for a crawled page.
// It is NOT a semantic score — it is calculated from page type priority and
// content quality metrics using a configurable weighted formula.
//
// Higher score means the page should be processed first by downstream AI modules.
// Score range: 0–100.
type ImportanceScore struct {
	// Score is the final composite importance score (0–100).
	Score int `json:"score"`
	// PageTypeScore is the contribution from the page type priority map (0–100).
	PageTypeScore int `json:"page_type_score"`
	// ContentScore is the contribution from content quality metrics (0–100).
	ContentScore int `json:"content_score"`
	// Rationale is a short, human-readable explanation of the score.
	// Example: "PageType=pricing(100) Content=high(tables:3,paragraphs:22,words:1840)"
	// This is fully deterministic — no AI involved.
	Rationale string `json:"rationale"`
}
