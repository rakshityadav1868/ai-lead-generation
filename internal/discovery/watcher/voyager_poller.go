package watcher

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// VoyagerPoller performs real Voyager HTTP GETs for claimed jobs.
//
// Competitor jobs intentionally do NOT scrape the competitor's employees.
// Flow: company posts → comments on those posts → commenters who show interest
// = warm leads (excluding people who work at the competitor).
type VoyagerPoller struct {
	Log       *slog.Logger
	Transport http.RoundTripper
	// MaxPosts limits how many competitor posts we open for comments (safety).
	MaxPosts int
	// MaxCommentsPerPost caps comment pages per post.
	MaxCommentsPerPost int
	// KnownWarmURLs, when set, returns already-in-Contacts profile URLs (lowercase)
	// so people-title fallback skips faces we already counted and keeps paging.
	KnownWarmURLs func(campaignID string) map[string]struct{}
}

// Poll runs one Voyager request pipeline for the job.
func (p VoyagerPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error) {
	if account == nil || strings.TrimSpace(account.LiAt) == "" {
		return nil, fmt.Errorf("voyager poller: account required")
	}
	client := voyager.NewHTTPClient(account, p.Transport)
	maxPosts := p.MaxPosts
	if maxPosts <= 0 {
		maxPosts = 5
	}

	switch job.JobKind {
	case signalstore.JobCompetitorPosts:
		return p.pollCompetitorCommenters(ctx, client, job, maxPosts)
	case signalstore.JobPainKeywords:
		return p.pollPainPostAuthors(ctx, client, job)
	case signalstore.JobHiring:
		// Jobs API often 500s. Keep people queries SHORT (LinkedIn returns 413 on long OR chains).
		kw := firstTitle(job)
		if kw == "" {
			kw = "VP Sales"
		}
		findings, err := p.pollTyped(ctx, client, job, signalstore.KindHiring, voyager.JobSearchPath(kw))
		if err == nil && len(findings) > 0 {
			return findings, nil
		}
		if p.Log != nil {
			p.Log.Info("hiring jobs empty/fail — people search fallback", "err", err)
		}
		// Max 3 short people searches per tick (ban-aware; skip non-ICP-only hits).
		return p.pollPeopleShort(ctx, client, job, signalstore.KindHiring, "", 3)
	case signalstore.JobJobChange:
		// Prefer LinkedIn "recently changed jobs" + short title (path evidence, no forged text).
		findings, err := p.pollPeopleShort(ctx, client, job, signalstore.KindJobChange, "recentlyChangedJobs:List(true)", 3)
		if err == nil && len(findings) > 0 {
			tagEvidence(findings, signalstore.EvidenceLinkedInRecentlyChangedJobs)
			return findings, nil
		}
		// Open title search (needs LooksLikeJobChange on real text).
		return p.pollPeopleShort(ctx, client, job, signalstore.KindJobChange, "", 2)
	case signalstore.JobFunding:
		// Short funding queries only (avoid 413). Real funding language required in text.
		findings, err := p.pollTyped(ctx, client, job, signalstore.KindFunding, voyager.SearchPostsPath("Series A SaaS"))
		if err == nil && len(findings) > 0 {
			return findings, nil
		}
		// Prefer people with funding words already in headline/summary.
		for _, q := range []string{"Series A VP Sales", "Series A CRO", "raised Series A"} {
			findings, err = p.pollTyped(ctx, client, job, signalstore.KindFunding, voyager.SearchPeoplePath(q))
			if err != nil || len(findings) == 0 {
				continue
			}
			var good []Finding
			for _, f := range findings {
				if signalstore.LooksLikeFunding(f.TextSnippet, f.PersonTitle) {
					good = append(good, f)
				}
			}
			if len(good) > 0 {
				return good, nil
			}
			// Return raw last set for audit if none have funding language.
		}
		return findings, err
	default:
		return p.pollTyped(ctx, client, job, kindForJob(job), voyager.SearchPostsPath(job.TargetKeyword))
	}
}

// pollCompetitorCommenters:
//  1. Load competitor company feed (posts only)
//  2. For each post, fetch comments
//  3. Emit commenters as findings — never the competitor's own staff
func (p VoyagerPoller) pollCompetitorCommenters(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob, maxPosts int) ([]Finding, error) {
	raw := strings.TrimSpace(job.TargetURL)
	if raw == "" {
		return nil, fmt.Errorf("voyager poller: empty competitor target")
	}
	if !voyager.IsLikelyCompanyURL(raw) && p.Log != nil {
		p.Log.Warn("competitor target should be linkedin.com/company/… URL",
			"job", job.ID, "target", raw, "slug", voyager.CompanyUniversalName(raw))
	}

	feedPath := voyager.CompanyUpdatesPath(raw)
	status, loc, body, err := client.GetJSON(ctx, feedPath)
	if err != nil {
		if p.Log != nil {
			p.Log.Warn("competitor feed failed", "job", job.ID, "path", feedPath, "status", status, "loc", loc, "err", err)
		}
		return nil, err
	}

	urns := extractActivityURNs(body)
	if p.Log != nil {
		p.Log.Info("competitor posts found", "job", job.ID, "posts", len(urns), "path", feedPath, "sample", sampleURNs(urns, 3))
	}
	if len(urns) == 0 {
		// No activity URNs — do NOT fall back to employee scrape.
		return nil, nil
	}
	if len(urns) > maxPosts {
		urns = urns[:maxPosts]
	}

	var out []Finding
	competitor := raw
	var nStaff, nNoInterest, nOK, nCommentFail int
	for _, urn := range urns {
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		default:
		}
		commenters, cerr := p.fetchCommenters(ctx, client, urn, job)
		if cerr != nil {
			nCommentFail++
			if p.Log != nil {
				p.Log.Warn("comments fetch failed", "job", job.ID, "urn", urn, "err", cerr)
			}
			continue
		}
		for _, f := range commenters {
			if signalstore.IsCompetitorStaff(f.PersonTitle, f.CompanyName, f.PersonName, competitor) {
				nStaff++
				if p.Log != nil {
					p.Log.Info("skip competitor staff", "name", f.PersonName, "title", f.PersonTitle)
				}
				continue
			}
			if !signalstore.CommentShowsInterest(f.TextSnippet) {
				nNoInterest++
				continue
			}
			f.SignalKind = signalstore.KindCompetitorEngagement
			// Always attribute to the post they commented on (not the company page).
			// personFromMap previously filled SourceURL with job.TargetURL (company).
			f.SourceURL = postPermalink(urn)
			if f.ObservedAt.IsZero() {
				f.ObservedAt = time.Now().UTC()
			}
			nOK++
			out = append(out, f)
		}
	}
	if p.Log != nil {
		p.Log.Info("competitor warm commenters",
			"job", job.ID, "count", len(out),
			"skipped_staff", nStaff, "skipped_no_interest", nNoInterest, "comment_api_fails", nCommentFail)
	}
	return dedupeFindings(out), nil
}

func (p VoyagerPoller) fetchCommenters(ctx context.Context, client *voyager.HTTPClient, activityURN string, job signalstore.WatcherJob) ([]Finding, error) {
	// Must be clean urn:li:activity:ID or urn:li:ugcPost:ID — not fs_socialDetail wrappers.
	urn := normalizePostURN(activityURN)
	if urn == "" {
		return nil, fmt.Errorf("invalid post urn %q", activityURN)
	}
	enc := url.QueryEscape(urn)
	// socialActions wants the URN path-encoded once (colons → %3A)
	pathEnc := strings.NewReplacer(":", "%3A", "(", "%28", ")", "%29", ",", "%2C").Replace(urn)
	paths := []string{
		"/voyager/api/feed/comments?count=20&q=comments&sortOrder=RELEVANCE&updateId=" + enc,
		"/voyager/api/feed/comments?count=20&q=comments&sortOrder=CHRON&updateId=" + enc,
		"/voyager/api/socialActions/" + pathEnc + "/comments?count=20&start=0",
		// Desktop permalink-style comments
		"/voyager/api/feed/updatesV2?commentsCount=20&likesCount=0&moduleKey=feed-item%3Adesktop&q=commentsPermalink&updateId=" + enc,
	}
	var lastErr error
	for _, path := range paths {
		status, _, body, err := client.GetJSON(ctx, path)
		if err != nil {
			lastErr = err
			_ = status
			continue
		}
		findings := parseCommentPeople(body, job, urn)
		if len(findings) > 0 {
			return findings, nil
		}
		// 200 empty — try next path
		lastErr = fmt.Errorf("comments empty for %s", urn)
	}
	return nil, lastErr
}

func (p VoyagerPoller) pollPainPostAuthors(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob) ([]Finding, error) {
	// Prefer content search; fall back to ROTATED title+page people search so
	// every pain keyword does not re-fetch the same top "VP Sales" profiles.
	out, err := p.pollTyped(ctx, client, job, signalstore.KindPainPost, voyager.SearchPostsPath(job.TargetKeyword))
	if err == nil && len(out) > 0 {
		return out, nil
	}
	kw := strings.TrimSpace(job.TargetKeyword)
	if p.Log != nil {
		p.Log.Info("pain content empty — people title fallback v2", "keyword", kw)
	}
	// Up to 4 rotated title+page queries; skip already-in-contacts faces.
	return p.pollPeopleShort(ctx, client, job, signalstore.KindPainPost, "", 4)
}

// shortBuyerTitleQueries are short LinkedIn people searches (long OR chains → HTTP 413).
func shortBuyerTitleQueries() []string {
	return []string{
		"VP Sales",
		"Head of Sales",
		"CRO",
		"Sales Director",
		"Head of Growth",
		"Demand Generation",
		"GTM",
		"Revenue Operations",
		"BDR Manager",
		"Sales Manager",
	}
}

// pollPeopleShort runs up to maxQueries short title searches (non-aggressive).
// Rotates title + start page by job id/keyword AND a 20-minute time bucket so the
// same pain job does not forever re-hit the same LinkedIn top-5.
// Skips profiles already in Contacts (KnownWarmURLs) so we keep paging for new faces.
func (p VoyagerPoller) pollPeopleShort(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob, kind, extraFilter string, maxQueries int) ([]Finding, error) {
	if maxQueries <= 0 {
		maxQueries = 1
	}
	if maxQueries > 5 {
		maxQueries = 5 // hard cap — flag risk
	}
	qs := shortBuyerTitleQueries()
	if maxQueries > len(qs) {
		maxQueries = len(qs)
	}
	icp := signalstore.ICPCriteria{
		Titles: job.ICPTitles, Seniorities: job.ICPSeniorities,
		Industries: job.ICPIndustries, Sizes: job.ICPSizes,
	}
	if len(icp.Titles) == 0 {
		icp.Titles = signalstore.DefaultSalesBuyerTitles()
	}
	if len(icp.Industries) == 0 {
		icp.Industries = signalstore.DefaultB2BICPIndustries()
	}
	known := map[string]struct{}{}
	if p.KnownWarmURLs != nil {
		if m := p.KnownWarmURLs(job.CampaignID); m != nil {
			known = m
		}
	}
	// Time bucket changes page/title every ~20m even for the same job id.
	bucket := time.Now().UTC().Unix() / (20 * 60)
	seed := fmt.Sprintf("%s|%s|%s|%d", job.ID, job.TargetKeyword, job.JobKind, bucket)
	titleBase := stableIndex(seed, len(qs))
	// Pages: LinkedIn sticky top results without start offset.
	pageStarts := []int{0, 5, 10, 15, 20, 25, 30}
	pageBase := stableIndex(seed+"|page", len(pageStarts))

	var collected []Finding
	seenURL := map[string]struct{}{}
	var lastErr error
	skippedKnown := 0

	for i := 0; i < maxQueries; i++ {
		q := qs[(titleBase+i)%len(qs)]
		start := pageStarts[(pageBase+i)%len(pageStarts)]
		path := voyager.SearchPeoplePathPaged(q, extraFilter, start, 5)
		if p.Log != nil {
			p.Log.Info("people search page", "kind", kind, "q", q, "start", start, "bucket", bucket)
		}
		findings, err := p.pollTyped(ctx, client, job, kind, path)
		lastErr = err
		if err != nil || len(findings) == 0 {
			continue
		}
		for _, f := range findings {
			if signalstore.IsLikelyNonBuyerTitle(f.PersonTitle) {
				continue
			}
			if signalstore.IsCompetitorStaffAny(f.PersonTitle, f.CompanyName, f.PersonName, job.TargetURL) {
				continue
			}
			if !signalstore.MatchICP(f.PersonTitle, f.CompanyName, f.CompanyDomain, icp) {
				continue
			}
			// Company must fit ICP industries (not bank/realty/etc. with VP Sales title).
			if ok, _ := signalstore.CompanyICPFit(f.PersonTitle, f.CompanyName, f.CompanyDomain, icp.Industries); !ok {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(f.PersonLinkedInURL))
			if key == "" {
				continue
			}
			if _, ok := known[key]; ok {
				skippedKnown++
				continue
			}
			if _, ok := seenURL[key]; ok {
				continue
			}
			seenURL[key] = struct{}{}
			collected = append(collected, f)
		}
		// Early stop once we have a few new faces (don't burn more gap slots).
		if len(collected) >= 3 {
			break
		}
	}
	if p.Log != nil && (skippedKnown > 0 || len(collected) > 0) {
		p.Log.Info("people search result",
			"kind", kind,
			"new_faces", len(collected),
			"skipped_already_contacts", skippedKnown,
		)
	}
	if len(collected) > 0 {
		return collected, nil
	}
	// All faces known or empty — return nil so we don't re-persist the same 4 dups.
	return nil, lastErr
}

// stableIndex maps s to [0,n) without crypto (job rotation only).
func stableIndex(s string, n int) int {
	if n <= 0 {
		return 0
	}
	var h uint32
	for i := 0; i < len(s); i++ {
		h = h*33 + uint32(s[i])
	}
	return int(h % uint32(n))
}

func tagEvidence(findings []Finding, code string) {
	for i := range findings {
		findings[i].Evidence = append(findings[i].Evidence, code)
	}
}

func (p VoyagerPoller) pollGeneric(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob, path string) ([]Finding, error) {
	return p.pollTyped(ctx, client, job, kindForJob(job), path)
}

func (p VoyagerPoller) pollTyped(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob, kind, path string) ([]Finding, error) {
	status, loc, body, err := client.GetJSON(ctx, path)
	if err != nil {
		if p.Log != nil {
			p.Log.Warn("voyager poll error", "job", job.ID, "kind", job.JobKind, "path", path, "status", status, "loc", loc, "err", err)
		}
		return nil, err
	}
	findings := parsePeopleFromJSON(body, job, kind)
	for i := range findings {
		findings[i].SignalKind = kind
		// Do NOT copy TargetKeyword into TextSnippet — that would fake funding/job-change
		// content heuristics. Real commentary must come from Voyager JSON.
		// Proof URL must be a real HTTP link (post/company/profile) — never a bare keyword.
		if !isHTTPProof(findings[i].SourceURL) {
			if isHTTPProof(job.TargetURL) {
				findings[i].SourceURL = job.TargetURL
			} else if findings[i].PersonLinkedInURL != "" {
				// People-title fallback: profile is the clickable proof of who we found.
				findings[i].SourceURL = findings[i].PersonLinkedInURL
			}
		}
	}
	out := dedupeFindings(findings)
	if p.Log != nil {
		p.Log.Info("voyager poll ok", "job", job.ID, "kind", kind, "status", status, "findings", len(out), "path", path)
	}
	return out, nil
}

func firstTitle(job signalstore.WatcherJob) string {
	if job.TargetKeyword != "" {
		return job.TargetKeyword
	}
	if len(job.ICPTitles) > 0 {
		return job.ICPTitles[0]
	}
	return "sales"
}

// --- parsing -----------------------------------------------------------------

// Only bare post URNs work with comments APIs. Wrappers like
// urn:li:fs_socialDetail:urn:li:ugcPost:123 404 if used as updateId.
var cleanPostURNRe = regexp.MustCompile(`urn:li:(?:activity|ugcPost|share):\d+`)

func normalizePostURN(s string) string {
	return cleanPostURNRe.FindString(s)
}

func extractActivityURNs(body []byte) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(u string) {
		u = normalizePostURN(u)
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	var root any
	if err := json.Unmarshal(body, &root); err == nil {
		walkJSON(root, func(m map[string]any) {
			for _, k := range []string{"urn", "entityUrn", "updateUrn", "id", "*updateUrn", "dashEntityUrn", "threadUrn"} {
				if v, ok := m[k].(string); ok {
					add(v)
				}
			}
			if um, ok := m["updateMetadata"].(map[string]any); ok {
				if v, ok := um["urn"].(string); ok {
					add(v)
				}
				if v, ok := um["shareUrn"].(string); ok {
					add(v)
				}
			}
			if sa, ok := m["socialDetail"].(map[string]any); ok {
				if v, ok := sa["urn"].(string); ok {
					add(v)
				}
				if v, ok := sa["threadId"].(string); ok {
					add(v)
				}
			}
		})
	}
	// Regex fallback over raw body (also strips socialDetail wrappers).
	for _, m := range cleanPostURNRe.FindAllString(string(body), 80) {
		add(m)
	}
	return out
}

func sampleURNs(urns []string, n int) []string {
	if len(urns) <= n {
		return urns
	}
	return urns[:n]
}

func parseCommentPeople(body []byte, job signalstore.WatcherJob, activityURN string) []Finding {
	now := time.Now().UTC()
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var out []Finding
	walkJSON(root, func(m map[string]any) {
		// Comment body
		commentText := strField(m, "commentary")
		if commentText == "" {
			commentText = strField(m, "text")
		}
		if commentText == "" {
			if c, ok := m["commenter"].(map[string]any); ok {
				_ = c
			}
		}
		// Prefer nested commenter / actor profile.
		var person map[string]any
		for _, key := range []string{"commenter", "actor", "author", "from"} {
			if nested, ok := m[key].(map[string]any); ok {
				person = nested
				break
			}
		}
		if person == nil {
			// Flat profile fields on the object itself.
			if strField(m, "publicIdentifier") != "" || strField(m, "firstName") != "" {
				person = m
			}
		}
		if person == nil {
			return
		}
		f := personFromMap(person, job, signalstore.KindCompetitorEngagement, now)
		if f.PersonLinkedInURL == "" && f.PersonName == "" {
			return
		}
		if commentText != "" {
			f.TextSnippet = truncate(commentText, 280)
		}
		// Always the post URN permalink — proof of which post they engaged on.
		f.SourceURL = postPermalink(activityURN)
		out = append(out, f)
	})
	return out
}

// postPermalink turns urn:li:activity:ID / ugcPost:ID into a LinkedIn feed URL.
func postPermalink(urn string) string {
	urn = normalizePostURN(urn)
	if urn == "" {
		return ""
	}
	return "https://www.linkedin.com/feed/update/" + urn
}

func parsePeopleFromJSON(body []byte, job signalstore.WatcherJob, kind string) []Finding {
	now := time.Now().UTC()
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var out []Finding
	walkJSON(root, func(m map[string]any) {
		// People search dash clusters: EntityResultViewModel cards.
		if f := personFromEntityResult(m, job, kind, now); f.PersonLinkedInURL != "" {
			out = append(out, f)
			return
		}
		f := personFromMap(m, job, kind, now)
		if f.PersonLinkedInURL == "" && f.PersonName == "" {
			return
		}
		// Require a profile URL for warm-lead promotion quality.
		if f.PersonLinkedInURL == "" {
			return
		}
		out = append(out, f)
	})
	return out
}

// personFromEntityResult parses LinkedIn dash search EntityResultViewModel cards
// (title/primarySubtitle/navigationUrl) used by people + content search.
func personFromEntityResult(m map[string]any, job signalstore.WatcherJob, kind string, now time.Time) Finding {
	typ := strField(m, "$type")
	if typ != "" && !strings.Contains(typ, "EntityResultViewModel") {
		return Finding{}
	}
	// Require either typed entity or a navigationUrl + title text structure.
	name := textView(m["title"])
	// primarySubtitle is usually the job title; secondary often location — join when useful.
	prim := textView(m["primarySubtitle"])
	sec := textView(m["secondarySubtitle"])
	title := prim
	if sec != "" && !strings.EqualFold(sec, prim) {
		// Keep location out of ICP title when it looks like a city-only line (no role words).
		secLow := strings.ToLower(sec)
		if strings.Contains(secLow, "sales") || strings.Contains(secLow, "revenue") ||
			strings.Contains(secLow, "growth") || strings.Contains(secLow, "vp") ||
			strings.Contains(secLow, "chief") || strings.Contains(secLow, "director") ||
			strings.Contains(secLow, "head") {
			title = strings.TrimSpace(prim + " | " + sec)
		}
	}
	if title == "" {
		title = sec
	}
	nav := strField(m, "navigationUrl")
	if nav == "" {
		if nc, ok := m["navigationContext"].(map[string]any); ok {
			nav = strField(nc, "url")
			if nav == "" {
				nav = strField(nc, "actionTarget")
			}
		}
	}
	// Drop privacy headless cards (no real /in/ profile).
	if strings.EqualFold(strings.TrimSpace(name), "LinkedIn Member") {
		return Finding{}
	}
	if !strings.Contains(strings.ToLower(nav), "/in/") {
		return Finding{}
	}
	// Strip query string from profile URL.
	if i := strings.IndexAny(nav, "?#"); i >= 0 {
		nav = nav[:i]
	}
	if name == "" || title == "" {
		// Still try if we have name + URL (title optional for parse; ICP may reject).
		if name == "" {
			return Finding{}
		}
	}
	if !signalstore.IsPlausibleWarmLead(name, title, nav, "") {
		return Finding{}
	}
	snippet := textView(m["summary"])
	if snippet == "" {
		snippet = title
	}
	// Prefer a real LinkedIn URL as proof: post/company target if http, else profile.
	src := ""
	if isHTTPProof(job.TargetURL) {
		src = job.TargetURL
	} else {
		src = nav // profile is always a clickable proof link
	}
	return Finding{
		SignalKind:        kind,
		PersonLinkedInURL: nav,
		PersonName:        name,
		PersonTitle:       title,
		SourceURL:         src,
		TextSnippet:       truncate(snippet, 280),
		ObservedAt:        now,
	}
}

// isHTTPProof is true when s is a usable proof link (not a search keyword).
func isHTTPProof(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	return strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") ||
		strings.HasPrefix(low, "linkedin.com/") || strings.HasPrefix(low, "www.linkedin.com/")
}

// textView extracts LinkedIn TextViewModel / plain string.
func textView(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		if s := strField(t, "text"); s != "" {
			return strings.TrimSpace(s)
		}
		if s := strField(t, "accessibilityText"); s != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func personFromMap(m map[string]any, job signalstore.WatcherJob, kind string, now time.Time) Finding {
	first := strField(m, "firstName")
	last := strField(m, "lastName")
	name := first
	if last != "" {
		if name != "" {
			name += " " + last
		} else {
			name = last
		}
	}
	// Prefer first+last. Bare "name" is often a UI label ("Available Positions").
	if name == "" {
		// Only accept generic "name" when we also have a strong person marker.
		if strField(m, "publicIdentifier") != "" || strField(m, "vanityName") != "" {
			name = strField(m, "name")
		}
	}
	pub := strField(m, "publicIdentifier")
	if pub == "" {
		pub = strField(m, "vanityName")
	}
	profileURL := strField(m, "navigationUrl")
	if profileURL == "" {
		profileURL = strField(m, "url")
	}
	if profileURL == "" && pub != "" {
		profileURL = "https://www.linkedin.com/in/" + pub
	}
	title := strField(m, "occupation")
	if title == "" {
		title = strField(m, "headline")
	}
	// Never promote "title" field into name — that yields "Technical Lead" as a contact.
	if title == "" && first != "" {
		title = strField(m, "title")
	}
	company := strField(m, "companyName")

	if !signalstore.IsPlausibleWarmLead(name, title, profileURL, pub) {
		return Finding{}
	}
	// Require first+last when possible (strongest person signal in Voyager mini-profiles).
	if first == "" || last == "" {
		// Allow if vanity looks like a real person slug (has hyphen or is long).
		if pub == "" || (!strings.Contains(pub, "-") && len(pub) < 6) {
			// Still allow two-word names from first+last path only — already empty.
			if first == "" && last == "" {
				// name came from "name" field only — already validated; keep if multi-word human.
				if len(strings.Fields(name)) < 2 {
					return Finding{}
				}
			}
		}
	}

	src := profileURL
	if isHTTPProof(job.TargetURL) {
		src = job.TargetURL
	}
	return Finding{
		SignalKind:        kind,
		PersonLinkedInURL: profileURL,
		PersonName:        name,
		PersonTitle:       title,
		CompanyName:       company,
		SourceURL:         src,
		TextSnippet:       truncate(strField(m, "commentary"), 280),
		ObservedAt:        now,
	}
}

func dedupeFindings(in []Finding) []Finding {
	seen := map[string]struct{}{}
	out := in[:0]
	for _, f := range in {
		k := strings.ToLower(f.PersonLinkedInURL)
		if k == "" {
			k = strings.ToLower(f.PersonName + "|" + f.PersonTitle)
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, f)
	}
	return out
}

func walkJSON(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, child := range t {
			walkJSON(child, fn)
		}
	case []any:
		for _, child := range t {
			walkJSON(child, fn)
		}
	}
}

func strField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	default:
		return ""
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
