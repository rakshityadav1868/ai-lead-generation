package markdown

import (
	"regexp"
	"strings"
)

// postProcess applies a sequence of deterministic transformations to the raw
// Markdown output from the html-to-markdown library, producing clean, normalized
// Markdown suitable for direct LLM consumption.
func postProcess(raw string) string {
	result := raw

	// 1. Normalize Windows line endings
	result = strings.ReplaceAll(result, "\r\n", "\n")
	result = strings.ReplaceAll(result, "\r", "\n")

	// 2. Collapse 3+ consecutive blank lines to exactly 2
	result = collapseBlankLines(result)

	// 3. Remove leading/trailing whitespace from each line
	// (but preserve indentation inside code blocks)
	result = trimLineEdges(result)

	// 4. Remove leading horizontal rules that are artifacts of header removal
	result = removeLeadingHRs(result)

	// 5. Remove trailing horizontal rules
	result = removeTrailingHRs(result)

	// 6. Normalize GFM table formatting (fix misaligned pipes)
	result = normalizeGFMTables(result)

	// 7. Final trim
	result = strings.TrimSpace(result) + "\n"

	return result
}

// collapseBlankLines reduces any run of 3 or more consecutive blank lines
// to exactly 2 blank lines. This prevents excessive whitespace in LLM input.
var multipleBlankLines = regexp.MustCompile(`\n{3,}`)

func collapseBlankLines(s string) string {
	return multipleBlankLines.ReplaceAllString(s, "\n\n")
}

// trimLineEdges trims trailing whitespace from each line while preserving
// content inside fenced code blocks (``` ... ```).
func trimLineEdges(s string) string {
	lines := strings.Split(s, "\n")
	inCodeBlock := false
	var out []string
	for _, line := range lines {
		trimmed := strings.TrimRight(line, " \t")
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
		}
		if inCodeBlock {
			// Preserve original line content inside code blocks
			out = append(out, line)
		} else {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, "\n")
}

// removeLeadingHRs removes horizontal rules (---) that appear at the very
// beginning of the document, which are artifacts of removing <hr> elements
// that immediately followed the removed <header> or <nav>.
var leadingHRPattern = regexp.MustCompile(`^(\s*---\s*\n)+`)

func removeLeadingHRs(s string) string {
	return leadingHRPattern.ReplaceAllString(s, "")
}

// removeTrailingHRs removes horizontal rules that appear at the very end of
// the document.
var trailingHRPattern = regexp.MustCompile(`(\n\s*---\s*)+\s*$`)

func removeTrailingHRs(s string) string {
	return trailingHRPattern.ReplaceAllString(s, "\n")
}

// normalizeGFMTables ensures that GFM table separators have valid alignment
// marker syntax. Some converters produce separator rows without the required
// minimum dashes, which breaks rendering.
//
// This is a best-effort fix - it ensures each cell in a separator row has
// at least "---" content.
var tableSepRow = regexp.MustCompile(`\|([|\s:-]+)\|`)
var cellContent = regexp.MustCompile(`[^|]+`)

func normalizeGFMTables(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if !strings.Contains(line, "|") {
			continue
		}
		// Check if this looks like a table separator row (contains only |, -, :, space)
		stripped := strings.TrimSpace(line)
		if isTableSepRow(stripped) {
			lines[i] = fixTableSepRow(stripped)
		}
	}
	return strings.Join(lines, "\n")
}

func isTableSepRow(line string) bool {
	if !strings.HasPrefix(line, "|") {
		return false
	}
	for _, ch := range line {
		if ch != '|' && ch != '-' && ch != ':' && ch != ' ' && ch != '\t' {
			return false
		}
	}
	return true
}

func fixTableSepRow(line string) string {
	parts := strings.Split(line, "|")
	fixed := make([]string, len(parts))
	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			fixed[i] = part // preserve empty first/last cells
			continue
		}
		// Ensure minimum "---"
		if len(strings.Trim(trimmed, ":-")) == 0 {
			// already valid separator, just ensure 3 chars
			if len(trimmed) < 3 {
				fixed[i] = " --- "
			} else {
				fixed[i] = " " + trimmed + " "
			}
		} else {
			fixed[i] = " --- "
		}
	}
	return strings.Join(fixed, "|")
}
