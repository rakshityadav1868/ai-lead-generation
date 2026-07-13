package linkedinposts

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// mapEngager converts one company-posts dataset row into a canonical Person when
// the row represents an ENGAGER (a reaction or a comment), attaching a SignalPost
// that records which competitor they engaged with. The competitor's own post rows
// (type == "post" with no reaction) are skipped — we want the audience, not the
// author.
//
// Row shapes (harvestapi):
//   - reaction: { "reactionType": "LIKE", "actor": {name, linkedinUrl, position}, "postId" }
//   - comment:  { "type": "comment", "author"/"actor": {name, linkedinUrl, ...}, "commentText" }
//   - post:     { "type": "post", "author": {...}, "content", "linkedinUrl" }  ← skipped
func mapEngager(raw map[string]any, competitor string) (provider.Person, bool) {
	typ := strings.ToLower(firstStr(raw, "type"))
	_, isReaction := raw["reactionType"]

	// Skip the competitor's own post rows — only engagers are leads.
	if typ == "post" && !isReaction {
		return provider.Person{}, false
	}

	var node map[string]any
	action := ""
	switch {
	case isReaction:
		node = firstMap(raw, "actor", "author")
		action = firstStr(raw, "reactionType")
	case typ == "comment" || hasAnyKey(raw, "commentText", "comment", "commentary"):
		node = firstMap(raw, "author", "actor", "commenter")
		action = "comment"
	default:
		node = firstMap(raw, "actor", "author")
	}
	if node == nil {
		return provider.Person{}, false
	}

	li := firstStr(node, "linkedinUrl", "profileUrl", "url", "publicIdentifier")
	name := firstStr(node, "name", "fullName")
	if li == "" && name == "" {
		return provider.Person{}, false
	}
	postURL := firstStr(raw, "postUrl", "post_url", "linkedinUrl", "url")

	p := provider.Person{
		FullName:    name,
		LinkedInURL: li,
		Headline:    firstStr(node, "position", "headline", "info", "occupation"),
		Title:       firstStr(node, "position", "title", "info"),
		Location:    firstStr(node, "location", "locationName"),
		Confidence:  0.65,
	}
	p.Signals = append(p.Signals, provider.Signal{
		Kind:       provider.SignalPost,
		Text:       engagementText(action, competitor),
		URL:        postURL,
		Source:     "linkedin-posts",
		ObservedAt: time.Now(),
		Confidence: 0.7,
	})
	return p, true
}

// mapAuthor converts one post-search dataset row into a canonical Person (the
// post author) carrying a SignalPost that records the pain post. Non-post rows
// (reactions/comments that a scrapeReactions run may interleave) are ignored.
//
// Row shape: { "type": "post", "linkedinUrl", "content",
//
//	"author": {name, linkedinUrl, publicIdentifier, info} }
func mapAuthor(raw map[string]any) (provider.Person, bool) {
	if typ := strings.ToLower(firstStr(raw, "type")); typ != "" && typ != "post" {
		return provider.Person{}, false
	}
	author := firstMap(raw, "author")
	if author == nil {
		return provider.Person{}, false
	}
	li := firstStr(author, "linkedinUrl", "profileUrl", "url", "publicIdentifier")
	name := firstStr(author, "name", "fullName")
	if li == "" && name == "" {
		return provider.Person{}, false
	}
	postURL := firstStr(raw, "linkedinUrl", "url", "postUrl")
	postText := firstStr(raw, "content", "text", "postText", "description")

	p := provider.Person{
		FullName:    name,
		LinkedInURL: li,
		Headline:    firstStr(author, "info", "headline", "occupation"),
		Title:       firstStr(author, "position", "title", "info"),
		Location:    firstStr(author, "location", "locationName"),
		Confidence:  0.6,
	}
	p.Signals = append(p.Signals, provider.Signal{
		Kind:       provider.SignalPost,
		Text:       painPostText(postText),
		URL:        postURL,
		Source:     "linkedin-posts",
		ObservedAt: time.Now(),
		Confidence: 0.6,
	})
	return p, true
}

// gateByICP applies a lenient ICP title filter to raw engagers/authors: a person
// whose headline/title matches any ICP target title is kept; a person with no
// title information is also kept (never dropped for lacking data — same philosophy
// as the rest of the discovery layer). When the ICP carries no titles, everyone
// passes.
func gateByICP(people []provider.Person, icp provider.ICP) []provider.Person {
	titles := trimAll(icp.Titles)
	if len(titles) == 0 {
		return people
	}
	lowered := make([]string, len(titles))
	for i, t := range titles {
		lowered[i] = strings.ToLower(t)
	}
	out := people[:0]
	for _, p := range people {
		hay := strings.ToLower(p.Title + " " + p.Headline)
		if strings.TrimSpace(hay) == "" {
			out = append(out, p) // no title info → keep
			continue
		}
		for _, t := range lowered {
			if t != "" && strings.Contains(hay, t) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

func engagementText(action, competitor string) string {
	verb := "Engaged with"
	switch strings.ToLower(action) {
	case "like", "reaction", "praise", "celebrate", "love", "insightful", "support", "funny", "empathy":
		verb = "Reacted to"
	case "comment":
		verb = "Commented on"
	}
	name := competitorName(competitor)
	if name == "" {
		return verb + " a competitor's post"
	}
	return fmt.Sprintf("%s %s's post", verb, name)
}

func painPostText(postText string) string {
	if strings.TrimSpace(postText) == "" {
		return "Publicly posted about a relevant pain point"
	}
	return "Pain post: " + truncate(postText, 240)
}

// competitorName pulls a readable name from a competitor LinkedIn company URL
// (…/company/<slug>) so the signal reads "Reacted to <slug>'s post".
func competitorName(u string) string {
	u = strings.TrimSpace(u)
	if i := strings.Index(u, "/company/"); i >= 0 {
		rest := strings.Trim(u[i+len("/company/"):], "/")
		if j := strings.IndexAny(rest, "/?"); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	return ""
}

// ── tiny typed accessors over map[string]any ─────────────────────────────────

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			if t := strings.TrimSpace(s); t != "" {
				return t
			}
		}
	}
	return ""
}

// firstMap returns the first key whose value is a nested object.
func firstMap(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		if v, ok := m[k].(map[string]any); ok {
			return v
		}
	}
	return nil
}

func hasAnyKey(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

func trimAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
