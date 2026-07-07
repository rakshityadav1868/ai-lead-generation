package parser

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

// LinkedIn markup varies across logged-in Voyager JSON, logged-out server HTML,
// and cached/AMP variants. Beyond Voyager (the primary source) two more
// structured fallbacks materially improve recall on non-Voyager pages:
// schema.org JSON-LD and OpenGraph meta tags. These are additive fallbacks —
// they only fill fields the primary extraction left empty.

var (
	ldJSONBlockPattern = regexp.MustCompile(`(?is)<script[^>]*type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
	ogMetaPattern      = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:([a-z_:]+)["'][^>]+content=["']([^"']*)["']`)
	ogMetaRevPattern   = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]+property=["']og:([a-z_:]+)["']`)
)

// schemaOrg is the subset of a schema.org Organization we read.
type schemaOrg struct {
	Type              json.RawMessage `json:"@type"`
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	URL               string          `json:"url"`
	Logo              json.RawMessage `json:"logo"`
	SameAs            json.RawMessage `json:"sameAs"`
	NumberOfEmployees json.RawMessage `json:"numberOfEmployees"`
	Address           json.RawMessage `json:"address"`
	Graph             []schemaOrg     `json:"@graph"`
}

// extractSchemaOrgOrg scans JSON-LD blocks for an Organization/Corporation
// record and returns it. ok is false when no organization schema is present.
func extractSchemaOrgOrg(rawHTML string) (schemaOrg, bool) {
	for _, m := range ldJSONBlockPattern.FindAllStringSubmatch(rawHTML, -1) {
		raw := strings.TrimSpace(html.UnescapeString(m[1]))
		if raw == "" {
			continue
		}
		// A block may be a single object, an array, or a @graph wrapper.
		if org, ok := findOrgInJSON(raw); ok {
			return org, true
		}
	}
	return schemaOrg{}, false
}

func findOrgInJSON(raw string) (schemaOrg, bool) {
	// Try single object (possibly with @graph).
	var one schemaOrg
	if err := json.Unmarshal([]byte(raw), &one); err == nil {
		if isOrgType(one.Type) && strings.TrimSpace(one.Name) != "" {
			return one, true
		}
		for _, g := range one.Graph {
			if isOrgType(g.Type) && strings.TrimSpace(g.Name) != "" {
				return g, true
			}
		}
	}
	// Try array of records.
	var many []schemaOrg
	if err := json.Unmarshal([]byte(raw), &many); err == nil {
		for _, o := range many {
			if isOrgType(o.Type) && strings.TrimSpace(o.Name) != "" {
				return o, true
			}
		}
	}
	return schemaOrg{}, false
}

// isOrgType matches "Organization", "Corporation", and their variants whether
// @type is a string or an array of strings.
func isOrgType(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	match := func(s string) bool {
		s = strings.ToLower(s)
		return strings.Contains(s, "organization") || strings.Contains(s, "corporation") || s == "company"
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return match(s)
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		for _, x := range arr {
			if match(x) {
				return true
			}
		}
	}
	return false
}

// extractOpenGraph returns the og: meta tags present on the page.
func extractOpenGraph(rawHTML string) map[string]string {
	out := map[string]string{}
	for _, m := range ogMetaPattern.FindAllStringSubmatch(rawHTML, -1) {
		out[strings.ToLower(m[1])] = html.UnescapeString(strings.TrimSpace(m[2]))
	}
	for _, m := range ogMetaRevPattern.FindAllStringSubmatch(rawHTML, -1) {
		key := strings.ToLower(m[2])
		if _, exists := out[key]; !exists {
			out[key] = html.UnescapeString(strings.TrimSpace(m[1]))
		}
	}
	return out
}

// enrichFromFallbacks fills empty fields on e from schema.org JSON-LD and then
// OpenGraph meta — never overwriting a value the primary extraction already
// found. Returns true if any structured fallback contributed data (used to
// raise parser certainty).
func enrichFromFallbacks(e *CompanyEntity, rawHTML string) bool {
	contributed := false

	if org, ok := extractSchemaOrgOrg(rawHTML); ok {
		contributed = true
		if e.Name == "" {
			e.Name = strings.TrimSpace(org.Name)
		}
		if e.Description == "" && strings.TrimSpace(org.Description) != "" {
			e.Description = strings.TrimSpace(org.Description)
			e.About = e.Description
		}
		if e.Website == "" && strings.TrimSpace(org.URL) != "" {
			e.Website = cleanWebsite(org.URL)
		}
		if e.LogoURL == "" {
			e.LogoURL = firstURLIn(org.Logo)
		}
	}

	og := extractOpenGraph(rawHTML)
	if len(og) > 0 {
		contributed = true
		if e.Name == "" {
			e.Name = cleanCompanyName(og["title"])
		}
		if e.Description == "" && og["description"] != "" {
			e.Description = og["description"]
			e.About = og["description"]
		}
		if e.LogoURL == "" && og["image"] != "" {
			e.LogoURL = og["image"]
		}
	}
	return contributed
}

func firstURLIn(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if m := regexp.MustCompile(`https?://[^"\\ ]+`).FindString(string(raw)); m != "" {
		return m
	}
	return ""
}
