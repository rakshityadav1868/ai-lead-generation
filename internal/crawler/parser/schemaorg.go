package parser

import (
	"encoding/json"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// extractSchemaOrg finds all <script type="application/ld+json"> blocks on
// the page and returns:
//   - RawBlocks: the raw JSON text of each block
//   - TypeNames: a shallow parse mapping @type → name (deterministic, no reasoning)
//
// This function never attempts to interpret relationships or semantic meaning.
// Full Schema.org reasoning belongs to the Business Understanding Engine.
func extractSchemaOrg(doc *goquery.Document) types.SchemaOrgData {
	data := types.SchemaOrgData{
		TypeNames: make(map[string]string),
	}

	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, s *goquery.Selection) {
		raw := strings.TrimSpace(s.Text())
		if raw == "" {
			return
		}
		data.RawBlocks = append(data.RawBlocks, raw)

		// Attempt shallow parse: extract @type and name fields only.
		// We try both a single object and an array of objects.
		shallowParse(raw, data.TypeNames)
	})

	if len(data.TypeNames) == 0 {
		data.TypeNames = nil
	}

	return data
}

// shallowParse attempts to extract @type → name mappings from a JSON-LD block.
// It handles three forms:
//  1. A single JSON object: { "@type": "...", "name": "..." }
//  2. An array of objects: [ { "@type": "...", "name": "..." }, ... ]
//  3. A @graph wrapper: { "@graph": [ ... ] }
func shallowParse(raw string, into map[string]string) {
	// Try array form first
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		for _, item := range arr {
			shallowParseObject(item, into)
		}
		return
	}

	// Try single object
	var obj json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err == nil {
		shallowParseObject(obj, into)
	}
}

// shallowParseObject extracts @type and name from a single JSON object.
// It also recurses into @graph arrays if present.
func shallowParseObject(raw json.RawMessage, into map[string]string) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return
	}

	// Handle @graph wrapper
	if graph, ok := m["@graph"]; ok {
		var arr []json.RawMessage
		if err := json.Unmarshal(graph, &arr); err == nil {
			for _, item := range arr {
				shallowParseObject(item, into)
			}
		}
		return
	}

	// Extract @type (may be a string or array of strings)
	typeVal, hasType := m["@type"]
	nameVal, hasName := m["name"]
	if !hasType {
		return
	}

	var typeName string
	if hasName {
		if err := json.Unmarshal(nameVal, &typeName); err != nil {
			typeName = ""
		}
	}

	// @type may be a string or an array
	var typeStr string
	if err := json.Unmarshal(typeVal, &typeStr); err == nil {
		// Single @type
		if typeStr != "" {
			into[typeStr] = typeName
		}
		return
	}

	var typeArr []string
	if err := json.Unmarshal(typeVal, &typeArr); err == nil {
		for _, t := range typeArr {
			if t != "" {
				into[t] = typeName
			}
		}
	}
}
