package unipile

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// Profile is a normalized LinkedIn person as it comes back from a people search,
// a post engager list, or a full profile retrieval. Fields are best-effort: a
// people-search item is sparse (name/headline/identifier), a retrieved profile
// is rich (location/summary/company). Mapping to the provider-neutral model
// happens in the provider adapter, not here.
type Profile struct {
	ProviderID       string
	PublicIdentifier string
	Name             string
	Headline         string
	Company          string
	Location         string
	Summary          string
	NetworkDistance  string
	LinkedInURL      string
}

// rawProfile is the union of fields Unipile uses across endpoints for a person.
// Every endpoint fills a different subset, so we read them all and normalize.
type rawProfile struct {
	ProviderID       string `json:"provider_id"`
	ID               string `json:"id"`
	PublicIdentifier string `json:"public_identifier"`
	Name             string `json:"name"`
	FirstName        string `json:"first_name"`
	LastName         string `json:"last_name"`
	Headline         string `json:"headline"`
	Occupation       string `json:"occupation"`
	Company          string `json:"company"`
	Location         string `json:"location"`
	LocationName     string `json:"location_name"`
	GeoLocation      string `json:"geo_location"`
	City             string `json:"city"`
	Country          string `json:"country"`
	Summary          string `json:"summary"`
	NetworkDistance  string `json:"network_distance"`
	ProfileURL       string `json:"profile_url"`
	LinkedInURL      string `json:"linkedin_url"`
}

// normalize maps a rawProfile into a Profile, mirroring Omentir's
// normalizeUnipileProfile: name falls back to "first last", the profile URL is
// constructed from the public identifier when absent, and location is picked
// from whichever field is populated.
func (rp rawProfile) normalize() Profile {
	name := strings.TrimSpace(rp.Name)
	if name == "" {
		name = strings.TrimSpace(strings.TrimSpace(rp.FirstName) + " " + strings.TrimSpace(rp.LastName))
	}
	title := firstNonEmpty(rp.Headline, rp.Occupation)
	loc := firstNonEmpty(rp.Location, rp.LocationName, rp.GeoLocation)
	if loc == "" {
		loc = strings.TrimSpace(strings.Trim(strings.TrimSpace(rp.City)+", "+strings.TrimSpace(rp.Country), ", "))
	}
	url := firstNonEmpty(rp.ProfileURL, rp.LinkedInURL)
	if url == "" && strings.TrimSpace(rp.PublicIdentifier) != "" {
		url = "https://www.linkedin.com/in/" + strings.TrimSpace(rp.PublicIdentifier)
	}
	return Profile{
		ProviderID:       firstNonEmpty(rp.ProviderID, rp.ID, rp.PublicIdentifier),
		PublicIdentifier: strings.TrimSpace(rp.PublicIdentifier),
		Name:             name,
		Headline:         title,
		Company:          strings.TrimSpace(rp.Company),
		Location:         loc,
		Summary:          strings.TrimSpace(rp.Summary),
		NetworkDistance:  strings.TrimSpace(rp.NetworkDistance),
		LinkedInURL:      url,
	}
}

// DedupeKey is the stable identity for a profile, used to skip candidates already
// in an agent's group (excludeKeys) and to dedupe within a run. Provider ID is
// most stable; fall back to the public identifier, then the URL.
func (p Profile) DedupeKey() string {
	if k := strings.TrimSpace(p.ProviderID); k != "" {
		return k
	}
	if k := strings.TrimSpace(p.PublicIdentifier); k != "" {
		return "pi:" + k
	}
	return "url:" + strings.ToLower(strings.TrimSpace(p.LinkedInURL))
}

// PeopleSearchParams targets a people search. Keywords is the query phrase;
// LocationIDs are resolved LinkedIn location IDs (via ResolveLocationIDs) so the
// filter is applied IN the search, not as a network-biased post-filter.
type PeopleSearchParams struct {
	AccountID   string
	Keywords    string
	LocationIDs []string
	// Limit is the per-page size Unipile returns (25 for title search, 40 for
	// keyword search per the engine limits).
	Limit int
	// MaxResults caps how many profiles to collect across pages (deep-paging
	// ceiling, e.g. 250). MaxPages bounds page count (e.g. 5).
	MaxResults int
	MaxPages   int
	// ExcludeKeys are DedupeKeys already known to the agent; matching profiles are
	// dropped as they stream in so deep paging keeps surfacing new people.
	ExcludeKeys map[string]struct{}
}

// SearchPeople runs a LinkedIn people search and returns normalized, deduped
// profiles. It pages until MaxResults/MaxPages is reached or the cursor runs out.
func (c *Client) SearchPeople(ctx context.Context, p PeopleSearchParams) ([]Profile, error) {
	q := url.Values{}
	q.Set("account_id", p.AccountID)
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	body := map[string]any{
		"api":      "classic",
		"category": "people",
		"keywords": p.Keywords,
	}
	if len(p.LocationIDs) > 0 {
		body["location"] = p.LocationIDs
	}
	return c.collectProfiles(ctx, "/api/v1/linkedin/search", q, body, p.MaxResults, p.MaxPages, p.ExcludeKeys)
}

// PostSearchParams targets a post search (category: "posts"). The posts it finds
// are then mined for engagers by the engine (comments/reactions).
type PostSearchParams struct {
	AccountID string
	Keywords  string
	Limit     int
	MaxPages  int
}

// PostRef is a post surfaced by a post search: enough to fetch its engagers.
type PostRef struct {
	ID     string
	URL    string
	Author string // author provider_id when present
}

// SearchPosts runs a LinkedIn post search and returns post references.
func (c *Client) SearchPosts(ctx context.Context, p PostSearchParams) ([]PostRef, error) {
	q := url.Values{}
	q.Set("account_id", p.AccountID)
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	body := map[string]any{
		"api":      "classic",
		"category": "posts",
		"keywords": p.Keywords,
	}
	var out []PostRef
	maxPages := p.MaxPages
	if maxPages <= 0 {
		maxPages = 2
	}
	err := c.postPaginate(ctx, "/api/v1/linkedin/search", q, body, maxPages, func(items json.RawMessage) (bool, error) {
		var raw []struct {
			ID       string `json:"id"`
			SocialID string `json:"social_id"`
			ShareURL string `json:"share_url"`
			URL      string `json:"url"`
			Author   struct {
				ProviderID string `json:"provider_id"`
				ID         string `json:"id"`
			} `json:"author"`
		}
		if err := json.Unmarshal(items, &raw); err != nil {
			return false, err
		}
		for _, r := range raw {
			id := firstNonEmpty(r.ID, r.SocialID)
			if id == "" {
				continue
			}
			out = append(out, PostRef{
				ID:     id,
				URL:    firstNonEmpty(r.ShareURL, r.URL),
				Author: firstNonEmpty(r.Author.ProviderID, r.Author.ID),
			})
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// collectProfiles is the shared people-collection loop for SearchPeople (and any
// other people-list endpoint): decode each page, normalize, drop excluded/dup
// keys, and stop once MaxResults is reached.
func (c *Client) collectProfiles(
	ctx context.Context,
	path string,
	q url.Values,
	body map[string]any,
	maxResults, maxPages int,
	exclude map[string]struct{},
) ([]Profile, error) {
	seen := make(map[string]struct{})
	var out []Profile
	err := c.postPaginate(ctx, path, q, body, maxPages, func(items json.RawMessage) (bool, error) {
		var raw []rawProfile
		if err := json.Unmarshal(items, &raw); err != nil {
			return false, err
		}
		for _, rp := range raw {
			prof := rp.normalize()
			key := prof.DedupeKey()
			if key == "" || key == "url:" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			if exclude != nil {
				if _, skip := exclude[key]; skip {
					continue
				}
			}
			seen[key] = struct{}{}
			out = append(out, prof)
			if maxResults > 0 && len(out) >= maxResults {
				return true, nil // deep-paging ceiling reached
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ResolveLocationIDs turns a free-text location ("United States", "London") into
// LinkedIn location IDs via GET /api/v1/linkedin/search/parameters. Location
// scoping must happen inside the search request; otherwise LinkedIn returns
// network-biased results. Returns the top `limit` IDs (default 1) per query.
func (c *Client) ResolveLocationIDs(ctx context.Context, accountID string, locations []string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 1
	}
	var ids []string
	seen := make(map[string]struct{})
	for _, loc := range locations {
		loc = strings.TrimSpace(loc)
		if loc == "" {
			continue
		}
		q := url.Values{}
		q.Set("account_id", accountID)
		q.Set("type", "LOCATION")
		q.Set("keywords", loc)
		q.Set("limit", strconv.Itoa(limit))
		var resp struct {
			Items []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"items"`
		}
		if err := c.get(ctx, "/api/v1/linkedin/search/parameters", q, &resp); err != nil {
			return ids, err
		}
		for i, it := range resp.Items {
			if i >= limit {
				break
			}
			id := strings.TrimSpace(it.ID)
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids, nil
}
