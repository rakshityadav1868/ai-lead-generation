package loader

// ContextBuilder manages token budgets for LLM context windows. It selects
// the highest-priority pages that fit within the budget and chunks large
// pages when necessary.
type ContextBuilder struct {
	// MaxTokens is the maximum token budget for a single LLM call.
	MaxTokens int
}

// NewContextBuilder creates a ContextBuilder with the given token budget.
func NewContextBuilder(maxTokens int) *ContextBuilder {
	if maxTokens <= 0 {
		maxTokens = 32000 // sensible default
	}
	return &ContextBuilder{MaxTokens: maxTokens}
}

// PageChunk represents a chunk of page content that fits within a token budget.
type PageChunk struct {
	// PageURL is the source page URL.
	PageURL string
	// PageType is the page classification.
	PageType string
	// Content is the text content of this chunk.
	Content string
	// EstimatedTokens is the approximate token count.
	EstimatedTokens int
	// ChunkIndex is the index of this chunk within the page (0 if unchunked).
	ChunkIndex int
	// TotalChunks is the total number of chunks for this page.
	TotalChunks int
}

// SelectPages returns the highest-priority pages that fit within the token
// budget. Pages are assumed to already be sorted by rank (descending).
func (cb *ContextBuilder) SelectPages(pages []RankedPage) []RankedPage {
	var selected []RankedPage
	remaining := cb.MaxTokens

	for _, p := range pages {
		if p.EstimatedTokens <= 0 {
			continue
		}
		if p.EstimatedTokens <= remaining {
			selected = append(selected, p)
			remaining -= p.EstimatedTokens
		} else if remaining > 500 {
			// Page is too large but we have budget left — it will be chunked.
			selected = append(selected, p)
			break
		}
	}

	return selected
}

// BuildChunks splits selected pages into chunks that each fit within the
// token budget. Small pages become a single chunk; large pages are split.
func (cb *ContextBuilder) BuildChunks(pages []RankedPage) []PageChunk {
	var chunks []PageChunk

	for _, p := range pages {
		content := p.Result.Markdown
		if content == "" {
			content = p.Result.CleanedHTML
		}
		if content == "" {
			continue
		}

		tokens := p.EstimatedTokens
		if tokens <= 0 {
			tokens = len(content) / 4
		}

		if tokens <= cb.MaxTokens {
			// Fits in one chunk.
			chunks = append(chunks, PageChunk{
				PageURL:         p.Result.URL,
				PageType:        string(p.Result.PageType),
				Content:         content,
				EstimatedTokens: tokens,
				ChunkIndex:      0,
				TotalChunks:     1,
			})
		} else {
			// Split into multiple chunks.
			pageChunks := chunkContent(content, cb.MaxTokens)
			for i, c := range pageChunks {
				chunks = append(chunks, PageChunk{
					PageURL:         p.Result.URL,
					PageType:        string(p.Result.PageType),
					Content:         c,
					EstimatedTokens: len(c) / 4,
					ChunkIndex:      i,
					TotalChunks:     len(pageChunks),
				})
			}
		}
	}

	return chunks
}

// chunkContent splits content into pieces that each fit within maxTokens.
// It tries to split on paragraph boundaries for cleaner chunks.
func chunkContent(content string, maxTokens int) []string {
	maxChars := maxTokens * 4 // approximate chars per token
	if len(content) <= maxChars {
		return []string{content}
	}

	var chunks []string
	remaining := content

	for len(remaining) > 0 {
		if len(remaining) <= maxChars {
			chunks = append(chunks, remaining)
			break
		}

		// Try to find a good split point (paragraph boundary).
		splitAt := maxChars
		for i := maxChars; i > maxChars/2; i-- {
			if i < len(remaining) && remaining[i] == '\n' && i+1 < len(remaining) && remaining[i+1] == '\n' {
				splitAt = i + 2
				break
			}
		}

		// Fallback: split at last newline within range.
		if splitAt == maxChars {
			for i := maxChars; i > maxChars/2; i-- {
				if i < len(remaining) && remaining[i] == '\n' {
					splitAt = i + 1
					break
				}
			}
		}

		if splitAt > len(remaining) {
			splitAt = len(remaining)
		}

		chunks = append(chunks, remaining[:splitAt])
		remaining = remaining[splitAt:]
	}

	return chunks
}
