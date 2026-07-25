package unipileengine

import (
	"context"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
)

// sourceKind classifies a discovery source.
type sourceKind int

const (
	kindTitle sourceKind = iota
	kindKeyword
	kindPostKeyword
	kindCompetitor
	kindFounder
)

// source is one unit of work in the run queue.
type source struct {
	kind  sourceKind
	value string // the title, keyword, or LinkedIn URL
}

// buildQueue assembles the run's source queue: title + keyword searches (sized
// by setup vs full run) plus every competitor and founder URL. The title/keyword
// windows rotate via the persisted cursor so a mature agent doesn't re-run the
// same queries first every day.
func (e *Engine) buildQueue(ctx context.Context, plan Plan) []source {
	titleN := e.limits.TitleSearchesSetup
	keywordN := e.limits.KeywordSearchesSetup
	if plan.FullRun {
		titleN = e.limits.TitleSearchesFull
		keywordN = e.limits.KeywordSearchesFull
	}

	offset := 0
	if e.cursor != nil {
		offset = e.cursor.Load(ctx)
	}

	// Source order mirrors Omentir: titles first (jobs that need the product are
	// always attempted), then competitor/founder URLs, THEN the wide keyword
	// block. The URL sources yield the highest-intent signal the engine has —
	// people who commented on a competitor's post (weight 3) — and the run is
	// bounded to 15 minutes, so they must be reached before the 16 keyword
	// searches (each of which fans out into post + comment lookups) can burn the
	// whole window.
	var q []source
	for _, t := range rotateWindow(dedupeNonEmpty(plan.Titles), offset, titleN) {
		q = append(q, source{kind: kindTitle, value: t})
	}
	for _, u := range dedupeNonEmpty(plan.CompetitorURLs) {
		q = append(q, source{kind: kindCompetitor, value: u})
	}
	for _, u := range dedupeNonEmpty(plan.FounderURLs) {
		q = append(q, source{kind: kindFounder, value: u})
	}
	for _, k := range rotateWindow(dedupeNonEmpty(plan.Keywords), offset, keywordN) {
		q = append(q, source{kind: kindKeyword, value: k})
	}
	for _, k := range dedupeNonEmpty(plan.PostKeywords) {
		q = append(q, source{kind: kindPostKeyword, value: k})
	}

	if e.cursor != nil {
		// Advance the rotation past everything this run covered, not by a single
		// step. A +1 advance slides a 12-wide window by one title per run, so
		// consecutive runs re-issue ~92% of the same queries and LinkedIn serves
		// the same first page — a mature agent then discovers nobody new.
		// Advancing by the larger window makes each run start on fresh queries
		// (until the list wraps).
		step := titleN
		if keywordN > step {
			step = keywordN
		}
		if step < 1 {
			step = 1
		}
		_ = e.cursor.Save(ctx, offset+step)
	}
	return q
}

// rotateWindow returns up to n items from items, starting at offset (mod len)
// and wrapping around, without repeats. This slides the selection window each
// run so different queries lead on different days.
func rotateWindow(items []string, offset, n int) []string {
	if len(items) == 0 || n <= 0 {
		return nil
	}
	if n > len(items) {
		n = len(items)
	}
	start := 0
	if l := len(items); l > 0 {
		start = ((offset % l) + l) % l
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, items[(start+i)%len(items)])
	}
	return out
}

func dedupeNonEmpty(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// collect runs every source and merges the people they surface into a deduped
// candidate map keyed by profile identity, accumulating signals per person.
func (e *Engine) collect(ctx context.Context, plan Plan, sources []source, locIDs []string) []*Candidate {
	byKey := make(map[string]*Candidate)
	var order []string // preserve first-seen order for deterministic ranking ties

	add := func(prof unipile.Profile, sig Signal) {
		if prof.IsAnonymized() {
			return
		}
		key := prof.DedupeKey()
		if key == "" || key == "url:" {
			return
		}
		if plan.ExcludeKeys != nil {
			if _, skip := plan.ExcludeKeys[key]; skip {
				return
			}
		}
		c, ok := byKey[key]
		if !ok {
			c = &Candidate{Profile: prof}
			byKey[key] = c
			order = append(order, key)
		}
		c.addSignal(sig)
	}

	for _, s := range sources {
		if ctx.Err() != nil {
			break
		}
		switch s.kind {
		case kindTitle:
			e.collectTitle(ctx, plan, s.value, locIDs, add)
		case kindKeyword:
			e.collectKeyword(ctx, plan, s.value, locIDs, add)
		case kindPostKeyword:
			e.collectPostKeyword(ctx, s.value, add)
		case kindCompetitor, kindFounder:
			e.collectURL(ctx, s.value, add)
		}
	}

	out := make([]*Candidate, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k])
	}
	return out
}

// collectTitle: people search scoped to the target locations → profile_search.
func (e *Engine) collectTitle(ctx context.Context, plan Plan, title string, locIDs []string, add func(unipile.Profile, Signal)) {
	profs, err := e.client.SearchPeople(ctx, unipile.PeopleSearchParams{
		AccountID:   e.accountID,
		Keywords:    title,
		LocationIDs: locIDs,
		Limit:       e.limits.ProfilesPerTitle,
		MaxResults:  min(e.limits.ProfilesPerTitle, e.limits.DeepPageMaxResults),
		MaxPages:    e.limits.DeepPageMaxPages,
		ExcludeKeys: plan.ExcludeKeys,
	})
	if err != nil {
		e.log.Debug("title search failed", "title", title, "error", err)
		return
	}
	for _, p := range profs {
		add(p, Signal{Type: SignalProfileSearch, Source: "Title search: " + title})
	}
}

// collectKeyword: people search + post search → engagers, all tagged
// keyword_search.
func (e *Engine) collectKeyword(ctx context.Context, plan Plan, keyword string, locIDs []string, add func(unipile.Profile, Signal)) {
	profs, err := e.client.SearchPeople(ctx, unipile.PeopleSearchParams{
		AccountID:   e.accountID,
		Keywords:    keyword,
		LocationIDs: locIDs,
		Limit:       e.limits.ProfilesPerKeyword,
		MaxResults:  min(e.limits.ProfilesPerKeyword, e.limits.DeepPageMaxResults),
		MaxPages:    e.limits.DeepPageMaxPages,
		ExcludeKeys: plan.ExcludeKeys,
	})
	if err == nil {
		for _, p := range profs {
			add(p, Signal{Type: SignalKeywordSearch, Source: "Keyword search: " + keyword})
		}
	} else {
		e.log.Debug("keyword search failed", "keyword", keyword, "error", err)
	}

	posts, err := e.client.SearchPosts(ctx, unipile.PostSearchParams{
		AccountID: e.accountID,
		Keywords:  keyword,
		Limit:     e.limits.PostsPerKeyword,
	})
	if err != nil {
		return
	}
	for _, post := range posts {
		if ctx.Err() != nil {
			return
		}
		engagers, _ := e.client.PostComments(ctx, e.accountID, post.ID, e.limits.CommentsPerPost)
		for _, p := range engagers {
			add(p, Signal{Type: SignalKeywordSearch, Source: "Commented on a post matching: " + keyword})
		}
	}
}

// collectPostKeyword: post search only → each post's commenters, tagged
// keyword_search. These phrases target posts where buyers complain/hire rather
// than people directly.
func (e *Engine) collectPostKeyword(ctx context.Context, keyword string, add func(unipile.Profile, Signal)) {
	posts, err := e.client.SearchPosts(ctx, unipile.PostSearchParams{
		AccountID: e.accountID,
		Keywords:  keyword,
		Limit:     e.limits.PostsPerKeyword,
	})
	if err != nil {
		e.log.Debug("post-keyword search failed", "keyword", keyword, "error", err)
		return
	}
	for _, post := range posts {
		if ctx.Err() != nil {
			return
		}
		engagers, _ := e.client.PostComments(ctx, e.accountID, post.ID, e.limits.CommentsPerPost)
		for _, p := range engagers {
			add(p, Signal{Type: SignalKeywordSearch, Source: "Commented on a post matching: " + keyword})
		}
	}
}

// collectURL: competitor/founder page → recent posts → comments + reactions,
// tagged post_comment / post_reaction.
func (e *Engine) collectURL(ctx context.Context, rawURL string, add func(unipile.Profile, Signal)) {
	id := unipile.IdentifierFromURL(rawURL)
	if id == "" {
		return
	}
	isCompany := strings.Contains(strings.ToLower(rawURL), "/company/") || strings.Contains(strings.ToLower(rawURL), "/school/")
	posts, err := e.client.ListProfilePosts(ctx, e.accountID, id, isCompany, e.limits.PostsPerSourceURL)
	if err != nil {
		e.log.Debug("list posts failed", "url", rawURL, "error", err)
		return
	}
	for _, post := range posts {
		if ctx.Err() != nil {
			return
		}
		comments, _ := e.client.PostComments(ctx, e.accountID, post.ID, e.limits.CommentsPerPost)
		for _, p := range comments {
			add(p, Signal{Type: SignalPostComment, Source: "Commented on a post by " + id})
		}
		reactions, _ := e.client.PostReactions(ctx, e.accountID, post.ID, e.limits.ReactionsPerPost)
		for _, p := range reactions {
			add(p, Signal{Type: SignalPostReaction, Source: "Reacted to a post by " + id})
		}
	}
}
