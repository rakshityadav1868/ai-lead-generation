package unipile

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// IsAnonymized reports whether the profile is the uncontactable "LinkedIn Member"
// placeholder LinkedIn returns for out-of-network people. These must be dropped
// both before enrichment (don't waste a profile view) and after (a retrieved
// profile can still resolve to the placeholder) — they can never be contacted.
func (p Profile) IsAnonymized() bool {
	n := strings.ToLower(strings.TrimSpace(p.Name))
	if n == "" || n == "linkedin member" || n == "linkedin profile" {
		return true
	}
	// No usable identity to enrich or contact.
	if strings.TrimSpace(p.ProviderID) == "" && strings.TrimSpace(p.PublicIdentifier) == "" {
		return true
	}
	return false
}

// ListProfilePosts lists recent posts for a profile or company page
// (GET /api/v1/users/{identifier}/posts). isCompany scopes the lookup to a
// company page. limit bounds how many posts to return (engine uses 5 per source
// URL). The returned PostRefs are then mined for engagers.
func (c *Client) ListProfilePosts(ctx context.Context, accountID, identifier string, isCompany bool, limit int) ([]PostRef, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, fmt.Errorf("unipile: empty profile identifier for posts")
	}
	q := url.Values{}
	q.Set("account_id", accountID)
	if isCompany {
		q.Set("is_company", "true")
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/v1/users/" + url.PathEscape(identifier) + "/posts"

	var out []PostRef
	err := c.paginate(ctx, path, q, 2, func(items json.RawMessage) (bool, error) {
		refs, err := parsePostRefs(items)
		if err != nil {
			return false, err
		}
		out = append(out, refs...)
		if limit > 0 && len(out) >= limit {
			out = out[:limit]
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PostComments returns the profiles that commented on a post
// (GET /api/v1/posts/{postId}/comments). Commenters are the highest-intent
// engagers (they took the time to write). limit bounds the page (engine uses 25).
func (c *Client) PostComments(ctx context.Context, accountID, postID string, limit int) ([]Profile, error) {
	return c.engagers(ctx, "/api/v1/posts/"+url.PathEscape(strings.TrimSpace(postID))+"/comments", accountID, limit)
}

// PostReactions returns the profiles that reacted to a post
// (GET /api/v1/posts/{postId}/reactions). Lower-intent than comments but still a
// signal. limit bounds the page (engine uses 25).
func (c *Client) PostReactions(ctx context.Context, accountID, postID string, limit int) ([]Profile, error) {
	return c.engagers(ctx, "/api/v1/posts/"+url.PathEscape(strings.TrimSpace(postID))+"/reactions", accountID, limit)
}

// EnrichProfile retrieves a full profile (GET /api/v1/users/{identifier} with
// linkedin_sections=*). This is ONE live profile view — the account-safety cap in
// the engine bounds how many run. identifier is a provider_id or public slug.
func (c *Client) EnrichProfile(ctx context.Context, accountID, identifier string) (Profile, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return Profile{}, fmt.Errorf("unipile: empty identifier for enrichment")
	}
	q := url.Values{}
	q.Set("account_id", accountID)
	q.Set("linkedin_sections", "*")
	var rp rawProfile
	if err := c.get(ctx, "/api/v1/users/"+url.PathEscape(identifier), q, &rp); err != nil {
		return Profile{}, err
	}
	return rp.normalize(), nil
}

// engagers is the shared comment/reaction collector: decode each engagement item,
// pull the actor profile out (author → user → from → profile, falling back to the
// item itself), normalize, drop anonymized/dup profiles.
func (c *Client) engagers(ctx context.Context, path, accountID string, limit int) ([]Profile, error) {
	q := url.Values{}
	q.Set("account_id", accountID)
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	seen := make(map[string]struct{})
	var out []Profile
	err := c.paginate(ctx, path, q, 2, func(items json.RawMessage) (bool, error) {
		var raws []json.RawMessage
		if err := json.Unmarshal(items, &raws); err != nil {
			return false, err
		}
		for _, raw := range raws {
			actor := actorFromEngagement(raw)
			prof := actor.normalize()
			if prof.IsAnonymized() {
				continue
			}
			key := prof.DedupeKey()
			if key == "" || key == "url:" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, prof)
			if limit > 0 && len(out) >= limit {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// actorFromEngagement pulls the person out of a comment or reaction item.
//
// The two endpoints do NOT share a shape, which is why "author" is decoded
// lazily instead of straight into a rawProfile:
//
//	reactions: {"author": {"id":…, "name":…, "headline":…, "profile_url":…}}
//	comments:  {"author": "Jane Doe",           ← display name, a STRING
//	            "author_details": {"id":…, "headline":…, "profile_url":…}}
//
// Decoding the comment form into a rawProfile fails on that string, and the
// old fallback then picked up the COMMENT's own id with no name — which reads
// as an anonymized profile and gets dropped. That silently discarded every
// commenter, the highest-intent signal the engine has.
func actorFromEngagement(raw json.RawMessage) rawProfile {
	var nested struct {
		Author        json.RawMessage `json:"author"`
		AuthorDetails *rawProfile     `json:"author_details"`
		User          *rawProfile     `json:"user"`
		From          *rawProfile     `json:"from"`
		Profile       *rawProfile     `json:"profile"`
	}
	if err := json.Unmarshal(raw, &nested); err == nil {
		// Comment form: profile in author_details, display name alongside it.
		if nested.AuthorDetails != nil {
			p := *nested.AuthorDetails
			if strings.TrimSpace(p.Name) == "" {
				var name string
				if json.Unmarshal(nested.Author, &name) == nil {
					p.Name = strings.TrimSpace(name)
				}
			}
			if usableActor(p) {
				return p
			}
		}
		// Reaction form: author is the profile object itself.
		if len(nested.Author) > 0 {
			var p rawProfile
			if json.Unmarshal(nested.Author, &p) == nil && usableActor(p) {
				return p
			}
		}
		for _, a := range []*rawProfile{nested.User, nested.From, nested.Profile} {
			if a != nil && usableActor(*a) {
				return *a
			}
		}
	}
	var self rawProfile
	_ = json.Unmarshal(raw, &self)
	return self
}

// usableActor reports whether a decoded actor carries enough identity to keep.
func usableActor(p rawProfile) bool {
	return p.ProviderID != "" || p.ID != "" || p.PublicIdentifier != "" || p.Name != ""
}

// parsePostRefs decodes a page of posts into PostRefs (shared by SearchPosts and
// ListProfilePosts).
func parsePostRefs(items json.RawMessage) ([]PostRef, error) {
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
		return nil, err
	}
	out := make([]PostRef, 0, len(raw))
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
	return out, nil
}
