package types

// EvidenceAnchor makes any piece of extracted content traceable back to its
// exact source location within the crawled site. Every future AI module can
// answer: "which page did this come from, and under which heading?"
//
// EvidenceAnchors are attached to InternalLinks to record where on the source
// page a link appeared. This enables the Business Understanding Engine to weight
// links differently based on their position (e.g., a link in the nav vs. a link
// inside a features section body).
type EvidenceAnchor struct {
	// PageURL is the URL of the page where this content was found.
	PageURL string `json:"page_url"`

	// PageType is the heuristic page type of the source page.
	PageType PageType `json:"page_type"`

	// NearestHeading is the text content of the nearest heading element
	// (h1–h6) that appears before this content in the DOM. Empty if no
	// heading precedes this content.
	NearestHeading string `json:"nearest_heading,omitempty"`

	// HeadingLevel is the level (1–6) of the NearestHeading. 0 if none.
	HeadingLevel int `json:"heading_level,omitempty"`

	// HeadingAnchor is the id attribute of the NearestHeading element,
	// enabling direct linking to the heading. Empty if the heading has no id.
	HeadingAnchor string `json:"heading_anchor,omitempty"`
}
