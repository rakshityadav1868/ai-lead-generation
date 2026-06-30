package deduplicator

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
)

// DeduplicatedCompany represents a company entity merged across multiple providers.
type DeduplicatedCompany struct {
	Name         string   `json:"name"`
	Website      string   `json:"website"`
	Description  string   `json:"description"`
	Industry     string   `json:"industry"`
	Employees    string   `json:"employees"`
	Funding      string   `json:"funding"`
	Location     string   `json:"location"`
	Confidence   float64  `json:"confidence"` // Maximum provider confidence
	Providers    []string `json:"providers"`    // List of providers who found it
	ProviderURLs []string `json:"provider_urls"` // List of all provider URLs
	Aliases      []string `json:"aliases"`
}

// Deduplicate merges duplicate raw CandidateCompany entries by domain or normalized name.
func Deduplicate(raw []providers.CandidateCompany) []DeduplicatedCompany {
	var merged []DeduplicatedCompany

	// Index by domain
	domainMap := make(map[string]int)
	// Index by normalized name
	nameMap := make(map[string]int)

	for _, c := range raw {
		if c.Name == "" {
			continue
		}

		domain := cleanDomain(c.Website)
		normName := normalizeName(c.Name)

		foundIndex := -1
		if domain != "" {
			if idx, ok := domainMap[domain]; ok {
				foundIndex = idx
			}
		}
		if foundIndex == -1 && normName != "" {
			if idx, ok := nameMap[normName]; ok {
				foundIndex = idx
			}
		}

		if foundIndex != -1 {
			// Merge into existing
			existing := &merged[foundIndex]
			merge(existing, c)

			// Update indices just in case website domain or name aliases were added
			if domain != "" {
				domainMap[domain] = foundIndex
			}
			newDomain := cleanDomain(existing.Website)
			if newDomain != "" {
				domainMap[newDomain] = foundIndex
			}
			nameMap[normName] = foundIndex
			nameMap[normalizeName(existing.Name)] = foundIndex
		} else {
			// Create new deduplicated entry
			newComp := DeduplicatedCompany{
				Name:         c.Name,
				Website:      c.Website,
				Description:  c.Description,
				Industry:     c.Industry,
				Employees:    c.Employees,
				Funding:      c.Funding,
				Location:     c.Location,
				Confidence:   c.Confidence,
				Providers:    []string{c.Provider},
				ProviderURLs: []string{c.ProviderURL},
				Aliases:      c.Aliases,
			}
			merged = append(merged, newComp)
			newIdx := len(merged) - 1

			if domain != "" {
				domainMap[domain] = newIdx
			}
			if normName != "" {
				nameMap[normName] = newIdx
			}
		}
	}

	return merged
}

func merge(existing *DeduplicatedCompany, incoming providers.CandidateCompany) {
	// Add name to aliases if different
	if incoming.Name != "" && incoming.Name != existing.Name {
		addAlias(existing, incoming.Name)
	}
	for _, alias := range incoming.Aliases {
		addAlias(existing, alias)
	}

	// Prefer incoming fields if existing is empty or if incoming provider has higher confidence
	if existing.Website == "" || (incoming.Website != "" && incoming.Confidence > existing.Confidence) {
		existing.Website = incoming.Website
	}
	if existing.Description == "" || (incoming.Description != "" && incoming.Confidence > existing.Confidence) {
		existing.Description = incoming.Description
	}
	if existing.Industry == "" || existing.Industry == "Technology" || (incoming.Industry != "" && incoming.Confidence > existing.Confidence && incoming.Industry != "Technology") {
		existing.Industry = incoming.Industry
	}
	if existing.Employees == "" || existing.Employees == "11-50" || (incoming.Employees != "" && incoming.Confidence > existing.Confidence) {
		existing.Employees = incoming.Employees
	}
	if existing.Funding == "" || existing.Funding == "Seed" || (incoming.Funding != "" && incoming.Confidence > existing.Confidence) {
		existing.Funding = incoming.Funding
	}
	if existing.Location == "" || existing.Location == "United States" || (incoming.Location != "" && incoming.Confidence > existing.Confidence) {
		existing.Location = incoming.Location
	}

	if incoming.Confidence > existing.Confidence {
		existing.Confidence = incoming.Confidence
	}

	// Add unique provider
	foundProvider := false
	for _, p := range existing.Providers {
		if p == incoming.Provider {
			foundProvider = true
			break
		}
	}
	if !foundProvider {
		existing.Providers = append(existing.Providers, incoming.Provider)
	}

	// Add unique provider URL
	foundURL := false
	for _, u := range existing.ProviderURLs {
		if u == incoming.ProviderURL {
			foundURL = true
			break
		}
	}
	if !foundURL && incoming.ProviderURL != "" {
		existing.ProviderURLs = append(existing.ProviderURLs, incoming.ProviderURL)
	}
}

func addAlias(c *DeduplicatedCompany, alias string) {
	for _, a := range c.Aliases {
		if a == alias {
			return
		}
	}
	c.Aliases = append(c.Aliases, alias)
}

func cleanDomain(webURL string) string {
	if webURL == "" {
		return ""
	}
	s := strings.ToLower(webURL)
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	return s
}

func normalizeName(name string) string {
	name = strings.ToLower(name)
	var sb strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
