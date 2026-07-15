package watcher

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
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
		// #2 priority: companies hiring ICP roles → return related ICP buyers
		// (people at actively-hiring companies with ICP titles).
		return p.pollHiring(ctx, client, job)
	case signalstore.JobJobChange:
		// PRIMARY path: LinkedIn "recently changed jobs" (~90d) + ICP buyer title.
		// Do NOT drop the filter for open people search — that floods non-changers.
		return p.pollJobChange(ctx, client, job)
	case signalstore.JobFunding:
		return p.pollFunding(ctx, client, job)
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
	// Pain leads must come from CONTENT (real posts about the keyword).
	// NEVER fall back to people-title search — that flooded Contacts with random
	// "VP Sales" faces who never posted about the pain (proof was only profile).
	path := voyager.SearchPostsPath(job.TargetKeyword)
	status, loc, body, err := client.GetJSON(ctx, path)
	if err != nil {
		if p.Log != nil {
			p.Log.Warn("pain content search failed", "keyword", job.TargetKeyword, "status", status, "loc", loc, "err", err)
		}
		return nil, err
	}
	findings := parseContentPostAuthors(body, job, signalstore.KindPainPost)
	kw := strings.TrimSpace(job.TargetKeyword)
	icp := jobICP(job)

	// Pain definition: real post + problem text we can solve + ICP buyer + ICP company.
	var out []Finding
	for _, f := range findings {
		if !isLinkedInPostURL(f.SourceURL) {
			continue
		}
		if !signalstore.LooksLikePainContent(f.TextSnippet, kw) {
			continue
		}
		if !passesPollerGates(f, icp, job.TargetURL) {
			continue
		}
		out = append(out, f)
	}
	out = dedupeFindings(out)
	if p.Log != nil {
		p.Log.Info("voyager poll ok", "job", job.ID, "kind", signalstore.KindPainPost,
			"status", status, "findings", len(out), "path", path,
			"keyword", kw,
			"note", "real posts about ICP problems only")
	}
	if len(out) == 0 {
		if p.Log != nil {
			p.Log.Info("pain content empty — skip (need real problem posts from ICP buyers)",
				"keyword", kw)
		}
		return nil, nil
	}
	return out, nil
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

// pollHiring finds ICP buyers who authored a REAL hiring post (proof URL).
//
// People-search activelyHiring alone is NOT used for promote — LinkedIn often
// returns ICP titles with junk insight chrome ("com.linkedin.voyager…", "6K
// followers") and no openable hiring post. User requirement: Open proof → post.
//
// Strategy: CONTENT search only ("we're hiring …") → author must be ICP buyer
// and SourceURL must be a feed/update or /posts/ link with hiring language.
func (p VoyagerPoller) pollHiring(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob) ([]Finding, error) {
	primary := strings.TrimSpace(job.TargetKeyword)
	if primary == "" {
		primary = firstTitle(job)
	}
	if primary == "" {
		primary = "VP Sales"
	}
	icp := jobICP(job)
	known := map[string]struct{}{}
	if p.KnownWarmURLs != nil {
		if m := p.KnownWarmURLs(job.CampaignID); m != nil {
			known = m
		}
	}

	var collected []Finding
	seenURL := map[string]struct{}{}
	var lastErr error
	skippedGate := 0
	skippedNoPost := 0
	skippedNoHireText := 0
	addFinding := func(f Finding) bool {
		// Hard: must be an openable LinkedIn post (not profile).
		if !isLinkedInPostURL(f.SourceURL) {
			skippedNoPost++
			return false
		}
		if signalstore.IsGarbageLinkedInChrome(f.TextSnippet) {
			skippedNoHireText++
			return false
		}
		if !signalstore.LooksLikeVerifiedHiring(f.TextSnippet, f.PersonTitle, f.Evidence...) {
			skippedNoHireText++
			return false
		}
		if !passesPollerGates(f, icp, job.TargetURL) {
			skippedGate++
			return false
		}
		key := strings.ToLower(strings.TrimSpace(f.PersonLinkedInURL))
		if key == "" {
			return false
		}
		if _, ok := known[key]; ok {
			return false
		}
		if _, ok := seenURL[key]; ok {
			return false
		}
		seenURL[key] = struct{}{}
		f.SignalKind = signalstore.KindHiring
		// Keep post snippet clean for Contacts "why" column.
		if snip := strings.TrimSpace(f.TextSnippet); len(snip) > 280 {
			f.TextSnippet = snip[:277] + "…"
		}
		collected = append(collected, f)
		return true
	}

	// CONTENT only — real posts with hiring language + post permalink as proof.
	contentQs := []string{
		`we're hiring ` + primary,
		`we are hiring ` + primary,
		`now hiring ` + primary,
		`hiring account executive`,
		`hiring sales development`,
		`join our sales team`,
		`we're hiring AE`,
		`open role sales`,
	}
	// Dedup queries.
	seenQ := map[string]struct{}{}
	var qs []string
	for _, q := range contentQs {
		q = strings.TrimSpace(q)
		k := strings.ToLower(q)
		if q == "" {
			continue
		}
		if _, ok := seenQ[k]; ok {
			continue
		}
		seenQ[k] = struct{}{}
		qs = append(qs, q)
	}

	for _, q := range qs {
		if len(collected) >= 6 {
			break
		}
		select {
		case <-ctx.Done():
			return collected, ctx.Err()
		default:
		}
		if p.Log != nil {
			p.Log.Info("hiring content search", "q", q, "note", "post proof required")
		}
		status, _, body, err := client.GetJSON(ctx, voyager.SearchPostsPath(q))
		_ = status
		if err != nil {
			lastErr = err
			if p.Log != nil {
				p.Log.Warn("hiring content search failed", "q", q, "err", err)
			}
			continue
		}
		for _, f := range parseContentPostAuthors(body, job, signalstore.KindHiring) {
			addFinding(f)
		}
	}

	if p.Log != nil {
		p.Log.Info("hiring result",
			"new_faces", len(collected),
			"skipped_no_post_proof", skippedNoPost,
			"skipped_no_hire_text", skippedNoHireText,
			"skipped_icp_gate", skippedGate,
			"title", primary,
			"note", "only LinkedIn hiring POSTs with openable proof URL",
		)
	}
	if len(collected) > 0 {
		return collected, nil
	}
	return nil, lastErr
}

// pollFunding only promotes findings with real funding language in post/snippet.
// Never returns raw people-search title hits.
func (p VoyagerPoller) pollFunding(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob) ([]Finding, error) {
	icp := jobICP(job)
	known := map[string]struct{}{}
	if p.KnownWarmURLs != nil {
		if m := p.KnownWarmURLs(job.CampaignID); m != nil {
			known = m
		}
	}
	var collected []Finding
	seenURL := map[string]struct{}{}
	var lastErr error
	add := func(f Finding) {
		if !signalstore.LooksLikeFunding(f.TextSnippet, f.PersonTitle) {
			return
		}
		if !passesPollerGates(f, icp, job.TargetURL) {
			return
		}
		key := strings.ToLower(strings.TrimSpace(f.PersonLinkedInURL))
		if key == "" {
			return
		}
		if _, ok := known[key]; ok {
			return
		}
		if _, ok := seenURL[key]; ok {
			return
		}
		seenURL[key] = struct{}{}
		f.SignalKind = signalstore.KindFunding
		collected = append(collected, f)
	}

	// CONTENT first — real raise announcements.
	for _, q := range []string{
		`"we raised" "Series A"`,
		`"raised our" Series`,
		`"Series A" "sales"`,
		`"funding" "GTM"`,
	} {
		if len(collected) >= 4 {
			break
		}
		select {
		case <-ctx.Done():
			return collected, ctx.Err()
		default:
		}
		if p.Log != nil {
			p.Log.Info("funding content search", "q", q)
		}
		status, _, body, err := client.GetJSON(ctx, voyager.SearchPostsPath(q))
		_ = status
		if err != nil {
			lastErr = err
			continue
		}
		// Prefer content authors when available.
		authors := parseContentPostAuthors(body, job, signalstore.KindFunding)
		if len(authors) > 0 {
			for _, f := range authors {
				add(f)
			}
			continue
		}
		// Fallback: typed post parse
		findings, err := p.pollTyped(ctx, client, job, signalstore.KindFunding, voyager.SearchPostsPath(q))
		if err != nil {
			lastErr = err
			continue
		}
		for _, f := range findings {
			add(f)
		}
	}
	if p.Log != nil {
		p.Log.Info("funding result", "new_faces", len(collected))
	}
	if len(collected) > 0 {
		return collected, nil
	}
	return nil, lastErr
}

// pollJobChange is the #1 priority path: ICP buyers who recently joined /
// whose CURRENT role started within the strategic window (default 150 days).
// Most people never post "I changed jobs" — so we:
//
//  1. SHORTLIST via people search (title + geo + recentlyChangedJobs filter)
//  2. VERIFY each shortlist profile: fetch experience, read current role start date
//  3. Promote only if start is within maxDays (VOYAGER_JOB_CHANGE_MAX_DAYS, default 150)
//
// Search never promotes alone. Posts/insights remain optional boosts.
func (p VoyagerPoller) pollJobChange(ctx context.Context, client *voyager.HTTPClient, job signalstore.WatcherJob) ([]Finding, error) {
	primary := strings.TrimSpace(job.TargetKeyword)
	if primary == "" {
		primary = firstTitle(job)
	}
	if primary == "" {
		primary = "VP Sales"
	}
	icp := jobICP(job)
	known := map[string]struct{}{}
	if p.KnownWarmURLs != nil {
		if m := p.KnownWarmURLs(job.CampaignID); m != nil {
			known = m
		}
	}
	geoIDs := peopleGeoIDs(job)
	maxDays := jobChangeMaxDays()

	var collected []Finding
	seenURL := map[string]struct{}{}
	var lastErr error
	skippedGate, icpMatchKept, skippedNoDate, profileOK, profileFail := 0, 0, 0, 0, 0

	// tryAddKind promotes a finding as job_change (needs verified recency) or icp_match
	// (strong title+company fit only — e.g. CRO at Cresta outside 90d window).
	tryAddKind := func(f Finding, kind string) bool {
		key := strings.ToLower(strings.TrimSpace(f.PersonLinkedInURL))
		if key == "" {
			return false
		}
		if _, ok := known[key]; ok {
			return false
		}
		if _, ok := seenURL[key]; ok {
			return false
		}
		if !passesPollerGates(f, icp, job.TargetURL) {
			skippedGate++
			return false
		}
		if kind == signalstore.KindJobChange {
			if !signalstore.LooksLikeVerifiedJobChange(f.TextSnippet, f.PersonTitle, f.Evidence...) {
				return false
			}
		}
		// KindICPMatch: title+company+geo gates only (passesPollerGates).
		seenURL[key] = struct{}{}
		if f.SourceURL == "" || !isHTTPProof(f.SourceURL) {
			f.SourceURL = f.PersonLinkedInURL
		}
		f.SignalKind = kind
		collected = append(collected, f)
		return true
	}

	// keepAsICPMatch promotes a strong ICP buyer who is NOT a verified 90d job-change.
	// Example: CRO at Cresta — title+company match, keep as "Matches your ICP".
	keepAsICPMatch := func(f Finding, reason string) bool {
		if strings.TrimSpace(f.TextSnippet) == "" || strings.EqualFold(strings.TrimSpace(f.TextSnippet), strings.TrimSpace(f.PersonTitle)) {
			co := strings.TrimSpace(f.CompanyName)
			t := strings.TrimSpace(f.PersonTitle)
			if co != "" {
				f.TextSnippet = fmt.Sprintf("Strong ICP fit: %s at %s — %s", t, co, reason)
			} else {
				f.TextSnippet = fmt.Sprintf("Strong ICP fit: %s — %s", t, reason)
			}
		}
		if tryAddKind(f, signalstore.KindICPMatch) {
			icpMatchKept++
			if p.Log != nil {
				p.Log.Info("icp match kept (not 90d job-change)",
					"name", f.PersonName,
					"title", f.PersonTitle,
					"company", f.CompanyName,
					"reason", reason,
				)
			}
			return true
		}
		return false
	}

	// verifyProfileDate fetches experience and attaches EvidenceProfileCurrentRoleRecent
	// when the current role started within maxDays.
	// ok=true → within window; old=true → profile said role is older than maxDays.
	// role is returned so old-role path can still enrich company/title for ICP match.
	verifyProfileDate := func(f Finding) (out Finding, ok bool, old bool) {
		publicID := voyager.PublicIDFromProfileURL(f.PersonLinkedInURL)
		if publicID == "" && f.ProfileURN == "" {
			skippedNoDate++
			return f, false, false
		}
		role, err := p.fetchCurrentRole(ctx, client, publicID, f.ProfileURN)
		if err != nil {
			profileFail++
			if p.Log != nil {
				p.Log.Info("job_change profile fetch failed",
					"vanity", publicID, "profile_urn", f.ProfileURN, "err", err)
			}
			return f, false, false
		}
		profileOK++
		if strings.TrimSpace(f.CompanyName) == "" && role.Company != "" {
			f.CompanyName = role.Company
		}
		if strings.TrimSpace(f.PersonTitle) == "" && role.Title != "" {
			f.PersonTitle = role.Title
		}
		if !role.HasStart {
			skippedNoDate++
			return f, false, false
		}
		if !voyager.RoleStartedWithin(role.Start, role.HasStart, maxDays, time.Now().UTC()) {
			days := voyager.DaysSinceStart(role.Start, role.HasStart, time.Now().UTC())
			if p.Log != nil {
				p.Log.Info("job_change role outside window — will try ICP match",
					"name", f.PersonName,
					"start", role.Start.Format("2006-01"),
					"days_ago", days,
					"max_days", maxDays,
					"title", role.Title,
					"company", role.Company,
				)
			}
			f.TextSnippet = fmt.Sprintf(
				"%s at %s · current role since %s (~%d days) — outside %d-day window, strong ICP fit",
				strings.TrimSpace(role.Title), strings.TrimSpace(role.Company),
				role.Start.Format("Jan 2006"), days, maxDays,
			)
			return f, false, true
		}
		days := voyager.DaysSinceStart(role.Start, role.HasStart, time.Now().UTC())
		f.Evidence = append(f.Evidence, signalstore.EvidenceProfileCurrentRoleRecent)
		f.TextSnippet = fmt.Sprintf(
			"Current role started %s (~%d days ago) — within %d-day strategic window · %s at %s",
			role.Start.Format("Jan 2006"), days, maxDays,
			strings.TrimSpace(role.Title), strings.TrimSpace(role.Company),
		)
		return f, true, false
	}

	// ── 1) SHORTLIST: people search (title + geo + recentlyChangedJobs) ─────
	filter := "recentlyChangedJobs:List(true)"
	var qs []string
	seenQ := map[string]struct{}{}
	addQ := func(q string) {
		q = strings.TrimSpace(q)
		if q == "" {
			return
		}
		k := strings.ToLower(q)
		if _, ok := seenQ[k]; ok {
			return
		}
		seenQ[k] = struct{}{}
		qs = append(qs, q)
	}
	addQ(primary)
	for _, t := range job.ICPTitles {
		addQ(t)
		if len(qs) >= 5 {
			break
		}
	}

	bucket := time.Now().UTC().Unix() / (20 * 60)
	pageStarts := []int{0, 5, 10, 15, 20}
	pageBase := stableIndex(job.ID+"|jc|"+fmt.Sprintf("%d", bucket), len(pageStarts))
	maxQ := 4
	if maxQ > len(qs) {
		maxQ = len(qs)
	}
	// Cap profile opens per job tick (LinkedIn budget).
	maxVerify := 10
	verified := 0

	for i := 0; i < maxQ; i++ {
		if len(collected) >= 6 || verified >= maxVerify {
			break
		}
		q := qs[i]
		start := pageStarts[(pageBase+i)%len(pageStarts)]
		path := peopleSearchPath(job, q, filter, start)
		if p.Log != nil {
			p.Log.Info("job_change people search", "q", q, "start", start,
				"filter", "recentlyChangedJobs", "geo_ids", geoIDs, "origin", "FACETED_SEARCH",
				"note", "pace + LinkedIn round-trip next (~20–35s); not stuck")
		}
		findings, err := p.pollTyped(ctx, client, job, signalstore.KindJobChange, path)
		lastErr = err
		if err != nil || len(findings) == 0 {
			continue
		}
		if p.Log != nil && len(findings) > 0 {
			f0 := findings[0]
			p.Log.Info("job_change shortlist sample",
				"n", len(findings),
				"name", f0.PersonName,
				"title", shortTitle(f0.PersonTitle),
				"company", f0.CompanyName,
				"linkedin", f0.PersonLinkedInURL,
				"note", "will verify strategic window (default ≤150d) on profiles that pass light title gate",
			)
		}
		for _, f := range findings {
			if len(collected) >= 6 || verified >= maxVerify {
				break
			}
			select {
			case <-ctx.Done():
				return collected, ctx.Err()
			default:
			}
			// Light pre-gate only (title + profile URL). Company/industry gates run
			// AFTER profile enrich + at EvaluateBuyer promote — otherwise we drop
			// every shortlist face and never open experience dates (UI stays empty).
			if why := jobChangeShortlistOK(f, icp, job.TargetURL); why != "" {
				skippedGate++
				if p.Log != nil {
					p.Log.Info("job_change shortlist skip",
						"name", f.PersonName,
						"title", shortTitle(f.PersonTitle),
						"company", f.CompanyName,
						"reason", why,
					)
				}
				continue
			}
			key := strings.ToLower(strings.TrimSpace(f.PersonLinkedInURL))
			if key == "" {
				skippedGate++
				continue
			}
			if _, ok := known[key]; ok {
				continue
			}
			if _, ok := seenURL[key]; ok {
				continue
			}
			// Shortlist tag only (does not promote by itself).
			if len(geoIDs) > 0 {
				f.Evidence = append(f.Evidence, signalstore.EvidenceLinkedInRecentlyChangedJobsGeo)
			}
			// Verify profile dates for strategic window; if outside window but still
			// a strong ICP buyer (title+company), keep as "Matches your ICP".
			verified++
			if p.Log != nil {
				p.Log.Info("job_change verifying profile window",
					"name", f.PersonName,
					"title", shortTitle(f.PersonTitle),
					"linkedin", f.PersonLinkedInURL,
					"max_days", maxDays,
				)
			}
			vf, ok, roleOld := verifyProfileDate(f)
			if ok {
				// Full ICP (incl. company) at promote time inside tryAddKind → EvaluateBuyer.
				if !passesPollerGates(vf, icp, job.TargetURL) {
					skippedGate++
					if p.Log != nil {
						p.Log.Info("job_change skip after profile (ICP/company)",
							"name", vf.PersonName, "title", shortTitle(vf.PersonTitle),
							"company", vf.CompanyName)
					}
					continue
				}
				tryAddKind(vf, signalstore.KindJobChange)
				continue
			}
			if roleOld {
				// e.g. CRO at Cresta since 2023 — not 90d, but still a great lead.
				if !passesPollerGates(vf, icp, job.TargetURL) {
					skippedGate++
					continue
				}
				keepAsICPMatch(vf, "title + company match your ICP")
				continue
			}
			// Profile fetch failed / no date: only promote with join language, not free-pass.
			if signalstore.LooksLikeLinkedInJobChangeInsight(f.TextSnippet) && passesPollerGates(f, icp, job.TargetURL) {
				tryAddKind(f, signalstore.KindJobChange)
			} else if p.Log != nil {
				p.Log.Info("job_change no profile date — skip (need role start in window or join language)",
					"name", f.PersonName, "title", shortTitle(f.PersonTitle))
			}
		}
	}

	// ── 2) CONTENT: join posts (optional — people who DID announce) ────────
	if len(collected) < 4 {
		contentQs := []string{
			`excited to join ` + primary,
			`thrilled to join ` + primary,
			`recently joined ` + primary,
			`new role as ` + primary,
		}
		for _, q := range contentQs {
			if len(collected) >= 6 {
				break
			}
			select {
			case <-ctx.Done():
				return collected, ctx.Err()
			default:
			}
			if p.Log != nil {
				p.Log.Info("job_change content search", "q", q)
			}
			status, _, body, err := client.GetJSON(ctx, voyager.SearchPostsPath(q))
			_ = status
			if err != nil {
				lastErr = err
				continue
			}
			for _, f := range parseContentPostAuthors(body, job, signalstore.KindJobChange) {
				// Post text is already join language → verified 90d-style job change.
				tryAddKind(f, signalstore.KindJobChange)
			}
		}
	}

	if p.Log != nil {
		p.Log.Info("job_change result",
			"new_faces", len(collected),
			"profile_ok", profileOK,
			"profile_fail", profileFail,
			"icp_match_kept", icpMatchKept,
			"skipped_no_date", skippedNoDate,
			"skipped_icp_gate", skippedGate,
			"max_days", maxDays,
			"title", primary,
			"geo_ids", len(geoIDs),
			"note", "90d = profile start within window; else keep strong ICP as Matches your ICP",
		)
	}
	if len(collected) > 0 {
		return collected, nil
	}
	return nil, lastErr
}

// jobChangeMaxDays is the strategic window (default 150). Override with
// VOYAGER_JOB_CHANGE_MAX_DAYS (e.g. 90 for tighter, 180 for six months).
func jobChangeMaxDays() int {
	// Local int parse — avoid importing os at top if already there
	v := strings.TrimSpace(os.Getenv("VOYAGER_JOB_CHANGE_MAX_DAYS"))
	if v == "" {
		return 150
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 14 {
		return 150
	}
	if n > 365 {
		return 365
	}
	return n
}

// fetchCurrentRole resolves experience dates for a profile.
// publicID is the /in/{vanity} slug (e.g. alexcramer from linkedin.com/in/alexcramer/).
// profileURN is optional urn:li:fsd_profile:ACo… from search cards.
//
// Working path (live-verified): memberIdentity + FullProfile decoration returns
// dateRange for the current role. Legacy /positions and /profileView return 410.
//
// IMPORTANT: each GetJSON paces 45–90s. Cap attempts to 2 so one person cannot
// look "stuck" for 5–10 minutes while we try dead endpoints.
func (p VoyagerPoller) fetchCurrentRole(ctx context.Context, client *voyager.HTTPClient, publicID, profileURN string) (voyager.CurrentRole, error) {
	publicID = voyager.SanitizePublicID(publicID)
	profileURN = strings.TrimSpace(profileURN)
	if publicID == "" && profileURN == "" {
		return voyager.CurrentRole{}, fmt.Errorf("empty public id and profile urn")
	}

	var lastErr error
	attempts := 0
	const maxProfileGETs = 2 // hard cap per person (safe pace × N = wall clock)

	tryPath := func(path, source string) (voyager.CurrentRole, bool) {
		if path == "" {
			return voyager.CurrentRole{}, false
		}
		if attempts >= maxProfileGETs {
			return voyager.CurrentRole{}, false
		}
		attempts++
		if p.Log != nil {
			p.Log.Info("job_change profile GET",
				"attempt", attempts,
				"max", maxProfileGETs,
				"source", source,
				"vanity", publicID,
			)
		}
		status, _, body, err := client.GetJSON(ctx, path)
		// Do NOT auto-retry 302 here — each retry burns another 45–90s gap and
		// looks like a hang. Session refresh happens on next EnsureSession.
		if err != nil {
			lastErr = err
			if p.Log != nil {
				p.Log.Info("job_change profile GET done",
					"source", source, "vanity", publicID, "err", err.Error())
			}
			return voyager.CurrentRole{}, false
		}
		if status != 200 || len(body) == 0 {
			lastErr = fmt.Errorf("status %d", status)
			if p.Log != nil {
				p.Log.Info("job_change profile GET done",
					"source", source, "vanity", publicID, "status", status)
			}
			return voyager.CurrentRole{}, false
		}
		role, perr := voyager.ParseCurrentRoleFromProfileJSON(body)
		if perr != nil {
			lastErr = perr
			if profileURN == "" {
				if urn := voyager.ExtractFsdProfileURNFromBody(body); urn != "" {
					profileURN = urn
				}
			}
			if p.Log != nil {
				p.Log.Info("job_change profile GET done",
					"source", source, "vanity", publicID, "status", status, "parse_err", perr.Error())
			}
			return voyager.CurrentRole{}, false
		}
		if role.Source == "" {
			role.Source = source
		}
		if p.Log != nil {
			p.Log.Info("job_change profile GET done",
				"source", source, "vanity", publicID, "status", status,
				"has_start", role.HasStart, "title", role.Title, "company", role.Company)
		}
		if role.HasStart {
			return role, true
		}
		lastErr = fmt.Errorf("role without start date (%s at %s)", role.Title, role.Company)
		if profileURN == "" {
			if urn := voyager.ExtractFsdProfileURNFromBody(body); urn != "" {
				profileURN = urn
			}
		}
		return role, false
	}

	// 1) Full decoration first (best chance of dateRange).
	// 2) Lite fallback only — skip legacy positionGroups vanity (often 410/slow).
	if publicID != "" {
		if role, ok := tryPath(voyager.ProfileMemberIdentityPath(publicID), "memberIdentity_full"); ok {
			return role, nil
		}
		if role, ok := tryPath(voyager.ProfileMemberIdentityLitePath(publicID), "memberIdentity_lite"); ok {
			return role, nil
		}
	}

	// 3) URN path only if we still have budget and a URN from parse/card.
	if profileURN != "" && attempts < maxProfileGETs {
		if role, ok := tryPath(voyager.ProfilePositionGroupsPathURN(profileURN), "positionGroupsURN"); ok {
			return role, nil
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("no role data for vanity=%q urn=%q", publicID, profileURN)
	}
	return voyager.CurrentRole{}, lastErr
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
	icp := jobICP(job)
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
	geoIDs := signalstore.GeoIDsForLocations(job.ICPLocations)

	var collected []Finding
	seenURL := map[string]struct{}{}
	var lastErr error
	skippedKnown := 0

	for i := 0; i < maxQueries; i++ {
		q := qs[(titleBase+i)%len(qs)]
		start := pageStarts[(pageBase+i)%len(pageStarts)]
		path := peopleSearchPath(job, q, extraFilter, start)
		if p.Log != nil {
			p.Log.Info("people search page", "kind", kind, "q", q, "start", start, "bucket", bucket, "geo_ids", len(geoIDs))
		}
		findings, err := p.pollTyped(ctx, client, job, kind, path)
		lastErr = err
		if err != nil || len(findings) == 0 {
			continue
		}
		for _, f := range findings {
			if !passesPollerGates(f, icp, job.TargetURL) {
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
	personLoc := ""
	if sec != "" && !strings.EqualFold(sec, prim) {
		secLow := strings.ToLower(sec)
		// Role words in secondary → treat as title supplement, not location.
		if strings.Contains(secLow, "sales") || strings.Contains(secLow, "revenue") ||
			strings.Contains(secLow, "growth") || strings.Contains(secLow, "vp") ||
			strings.Contains(secLow, "chief") || strings.Contains(secLow, "director") ||
			strings.Contains(secLow, "head") || strings.Contains(secLow, "manager") {
			title = strings.TrimSpace(prim + " | " + sec)
		} else {
			// City/region line ("Jaipur", "San Francisco Bay Area") — capture for geo gate.
			personLoc = strings.TrimSpace(sec)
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
	// LinkedIn sometimes puts "Changed jobs in the past 90 days" on insights,
	// not summary. Capture that — it's the only trustworthy free-account signal.
	insightText := extractEntityInsightsText(m)
	if insightText != "" {
		if snippet == "" {
			snippet = insightText
		} else if !strings.Contains(strings.ToLower(snippet), strings.ToLower(insightText)) {
			snippet = strings.TrimSpace(snippet + " | " + insightText)
		}
	}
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
	var evidence []string
	if signalstore.LooksLikeLinkedInJobChangeInsight(snippet) {
		evidence = append(evidence, signalstore.EvidenceLinkedInRecentlyChangedJobs)
	}
	if signalstore.LooksLikeLinkedInHiringInsight(snippet) {
		evidence = append(evidence, signalstore.EvidenceLinkedInActivelyHiring)
	}
	// fsd_profile URN from card (preferred for experience API over vanity alone).
	profileURN := voyager.ExtractFsdProfileURNFromMap(m)
	// Employer often only appears as "VP Sales at Acme" in the subtitle — extract it
	// so company ICP gates work after shortlist (search cards rarely set companyName).
	company := signalstore.ResolveEmployer(title, "")
	return Finding{
		SignalKind:        kind,
		PersonLinkedInURL: nav,
		PersonName:        name,
		PersonTitle:       title,
		CompanyName:       company,
		PersonLocation:    personLoc,
		ProfileURN:        profileURN,
		PhotoURL:          extractProfilePhotoURL(m),
		SourceURL:         src,
		TextSnippet:       truncate(snippet, 280),
		ObservedAt:        now,
		Evidence:          evidence,
	}
}

// extractEntityInsightsText pulls human-readable insight lines from a search card
// (e.g. "Changed jobs in the past 90 days").
func extractEntityInsightsText(m map[string]any) string {
	var parts []string
	seen := map[string]struct{}{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		k := strings.ToLower(s)
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		parts = append(parts, s)
	}
	// insights can be []any of maps with text / title / insightImage
	if raw, ok := m["insights"]; ok {
		switch v := raw.(type) {
		case []any:
			for _, item := range v {
				walkInsightNode(item, add)
			}
		case map[string]any:
			walkInsightNode(v, add)
		}
	}
	// Some recipes nest under insightsPresence / simpleInsight
	for _, k := range []string{"insightsPresence", "simpleInsight", "insight"} {
		if v, ok := m[k]; ok {
			walkInsightNode(v, add)
		}
	}
	return strings.Join(parts, " | ")
}

func walkInsightNode(node any, add func(string)) {
	switch v := node.(type) {
	case string:
		add(v)
	case map[string]any:
		if t := textView(v["text"]); t != "" {
			add(t)
		}
		if t := textView(v["title"]); t != "" {
			add(t)
		}
		if t := textView(v["subtitle"]); t != "" {
			add(t)
		}
		if t := strField(v, "text"); t != "" {
			add(t)
		}
		for _, child := range v {
			switch child.(type) {
			case map[string]any, []any:
				walkInsightNode(child, add)
			}
		}
	case []any:
		for _, item := range v {
			walkInsightNode(item, add)
		}
	}
}

// jobICP builds write-time ICP criteria from a watcher job (with defaults).
// Locations always default to US/UK/CA/AU so we never accept cookie-local India
// results when campaign countries failed to load.
func jobICP(job signalstore.WatcherJob) signalstore.ICPCriteria {
	icp := signalstore.ICPCriteria{
		Titles: job.ICPTitles, Seniorities: job.ICPSeniorities,
		Industries: job.ICPIndustries, Sizes: job.ICPSizes,
		Locations: job.ICPLocations,
	}
	if len(icp.Titles) == 0 {
		icp.Titles = signalstore.DefaultSalesBuyerTitles()
	}
	if len(icp.Industries) == 0 {
		icp.Industries = signalstore.DefaultB2BICPIndustries()
	}
	if len(icp.Locations) == 0 {
		icp.Locations = append([]string(nil), defaultICPLocations...)
	}
	return icp
}

// defaultICPLocations is used when campaign countries are missing so we never
// fall back to the cookie account's local LinkedIn suggestions.
var defaultICPLocations = []string{"United States", "United Kingdom", "Canada", "Australia"}

// peopleGeoIDs returns LinkedIn geo IDs for the job (campaign countries or defaults).
// Cap at 4 IDs — long geoUrn lists often return empty results on free accounts.
func peopleGeoIDs(job signalstore.WatcherJob) []string {
	geoIDs := signalstore.GeoIDsForLocations(job.ICPLocations)
	if len(geoIDs) == 0 {
		geoIDs = signalstore.GeoIDsForLocations(defaultICPLocations)
	}
	const maxGeo = 4
	if len(geoIDs) > maxGeo {
		geoIDs = geoIDs[:maxGeo]
	}
	return geoIDs
}

// peopleSearchPath builds a geo-scoped people search path for the job.
// Always applies campaign ICP geoUrns so cookie-local suggestions are not used.
func peopleSearchPath(job signalstore.WatcherJob, keyword, extraFilter string, start int) string {
	return voyager.SearchPeoplePathPaged(keyword, extraFilter, start, 5, peopleGeoIDs(job))
}

// passesPollerGates is the pre-persist filter used inside poll loops.
func passesPollerGates(f Finding, icp signalstore.ICPCriteria, competitorTarget string) bool {
	if signalstore.IsLikelyNonBuyerTitle(f.PersonTitle) {
		return false
	}
	if signalstore.IsCompetitorStaffAny(f.PersonTitle, f.CompanyName, f.PersonName, competitorTarget) {
		return false
	}
	if !signalstore.MatchICP(f.PersonTitle, f.CompanyName, f.CompanyDomain, icp) {
		return false
	}
	if ok, _ := signalstore.LocationICPFit(f.PersonLocation, f.PersonTitle, f.CompanyName, icp.Locations); !ok {
		return false
	}
	if ok, _ := signalstore.HasRealEmployer(f.PersonTitle, f.CompanyName); !ok {
		return false
	}
	if ok, _ := signalstore.CompanyICPFit(f.PersonTitle, f.CompanyName, f.CompanyDomain, icp.Industries); !ok {
		return false
	}
	return true
}

// jobChangeShortlistOK is a LIGHT gate before spending profile GETs.
// Returns "" if OK to verify; else a short skip reason.
// Company/industry fit is deferred until after experience enrich.
func jobChangeShortlistOK(f Finding, icp signalstore.ICPCriteria, competitorTarget string) string {
	if strings.TrimSpace(f.PersonLinkedInURL) == "" || !strings.Contains(strings.ToLower(f.PersonLinkedInURL), "/in/") {
		return "missing /in/ profile URL"
	}
	if strings.TrimSpace(f.PersonName) == "" {
		return "empty name"
	}
	if strings.TrimSpace(f.PersonTitle) == "" {
		return "empty title"
	}
	if signalstore.IsLikelyNonBuyerTitle(f.PersonTitle) {
		return "non-buyer title noise"
	}
	if signalstore.IsCompetitorStaffAny(f.PersonTitle, f.CompanyName, f.PersonName, competitorTarget) {
		return "competitor/peer staff"
	}
	if !signalstore.MatchICP(f.PersonTitle, f.CompanyName, f.CompanyDomain, icp) {
		return "title does not match ICP buyer roles"
	}
	if ok, why := signalstore.LocationICPFit(f.PersonLocation, f.PersonTitle, f.CompanyName, icp.Locations); !ok {
		return why
	}
	return ""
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

// isLinkedInPostURL is true for feed/update, activity, ugcPost, or /posts/ URLs.
// Profile /in/ links are NOT post proof (pain people-search abuse).
func isLinkedInPostURL(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || !isHTTPProof(s) {
		return false
	}
	low := strings.ToLower(s)
	return strings.Contains(low, "/feed/update/") ||
		strings.Contains(low, "activity:") ||
		strings.Contains(low, "ugcpost:") ||
		strings.Contains(low, "/posts/") ||
		strings.Contains(low, "urn:li:activity:") ||
		strings.Contains(low, "urn:li:ugcpost:")
}

// parseContentPostAuthors extracts post authors from CONTENT search results.
// Each finding must have SourceURL = the post (not the author profile alone).
func parseContentPostAuthors(body []byte, job signalstore.WatcherJob, kind string) []Finding {
	now := time.Now().UTC()
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var out []Finding
	walkJSON(root, func(m map[string]any) {
		typ := strField(m, "$type")
		if typ != "" && !strings.Contains(typ, "EntityResultViewModel") {
			return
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
		// Content cards: post URL or activity URN on the entity.
		postURL := ""
		if isLinkedInPostURL(nav) {
			postURL = nav
		}
		if postURL == "" {
			// trackingUrn / entityUrn / backendUrn may carry activity.
			for _, k := range []string{"trackingUrn", "entityUrn", "backendUrn", "*socialDetail", "urn"} {
				if u := normalizePostURN(strField(m, k)); u != "" {
					postURL = postPermalink(u)
					break
				}
			}
		}
		if postURL == "" {
			// Nested socialDetail / updateMetadata
			if um, ok := m["updateMetadata"].(map[string]any); ok {
				if u := normalizePostURN(strField(um, "urn")); u != "" {
					postURL = postPermalink(u)
				}
			}
		}
		if postURL == "" {
			return // not a content/post card
		}

		// Author profile: nested actor / insightFacePile / *actor
		var actor map[string]any
		for _, key := range []string{"actor", "*actor", "primaryActor", "commenter", "author"} {
			if nested, ok := m[key].(map[string]any); ok {
				actor = nested
				break
			}
		}
		// Sometimes actor is under image insights or "relatedTrackingId" siblings — try walk one level.
		if actor == nil {
			if img, ok := m["image"].(map[string]any); ok {
				if a, ok := img["actionTarget"].(string); ok && strings.Contains(a, "/in/") {
					// rare
					_ = a
				}
			}
		}

		name, title, profile, photo := "", "", "", ""
		if actor != nil {
			f := personFromMap(actor, job, kind, now)
			name, title, profile, photo = f.PersonName, f.PersonTitle, f.PersonLinkedInURL, f.PhotoURL
		}
		// Fallbacks from card chrome: title can be post text; subtitle author name.
		if name == "" {
			// For content, title is often the post headline — use primarySubtitle as name when nav is post.
			name = textView(m["primarySubtitle"])
			if name == "" {
				name = textView(m["title"])
			}
		}
		if title == "" {
			title = textView(m["secondarySubtitle"])
			if title == "" {
				title = textView(m["primarySubtitle"])
			}
		}
		// Profile URL from card if still missing.
		if profile == "" {
			// Some cards put author /in/ in insightsNavigationUrl
			for _, k := range []string{"insightsNavigationUrl", "actorNavigationUrl"} {
				u := strField(m, k)
				if strings.Contains(strings.ToLower(u), "/in/") {
					if i := strings.IndexAny(u, "?#"); i >= 0 {
						u = u[:i]
					}
					profile = u
					break
				}
			}
		}
		if profile == "" || !strings.Contains(strings.ToLower(profile), "/in/") {
			return
		}
		if strings.EqualFold(strings.TrimSpace(name), "LinkedIn Member") || name == "" {
			return
		}
		if !signalstore.IsPlausibleWarmLead(name, title, profile, "") {
			return
		}
		snippet := textView(m["summary"])
		if snippet == "" {
			snippet = textView(m["title"]) // post text
		}
		if photo == "" {
			photo = extractProfilePhotoURL(m)
			if photo == "" && actor != nil {
				photo = extractProfilePhotoURL(actor)
			}
		}
		out = append(out, Finding{
			SignalKind:        kind,
			PersonLinkedInURL: profile,
			PersonName:        name,
			PersonTitle:       title,
			PhotoURL:          photo,
			SourceURL:         postURL,
			TextSnippet:       truncate(snippet, 280),
			ObservedAt:        now,
		})
	})
	return out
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
		PhotoURL:          extractProfilePhotoURL(m),
		SourceURL:         src,
		TextSnippet:       truncate(strField(m, "commentary"), 280),
		ObservedAt:        now,
	}
}

// extractProfilePhotoURL finds a media.licdn.com (or https) profile image in a
// Voyager person / EntityResultViewModel map. Prefers the largest vectorImage artifact.
func extractProfilePhotoURL(m map[string]any) string {
	if m == nil {
		return ""
	}
	// Common direct keys.
	for _, key := range []string{"profilePicture", "picture", "image", "avatar", "photo"} {
		if u := photoURLFromAny(m[key]); u != "" {
			return u
		}
	}
	// EntityResultViewModel often nests under image.attributes[].detailData…
	if img, ok := m["image"].(map[string]any); ok {
		if u := photoURLFromAny(img); u != "" {
			return u
		}
	}
	// Nested profilePicture object on mini profiles / commenters.
	if pp, ok := m["profilePicture"].(map[string]any); ok {
		if u := photoURLFromAny(pp); u != "" {
			return u
		}
	}
	// Deep walk once for vectorImage (bounded).
	var best string
	var bestW int
	walkJSON(m, func(node map[string]any) {
		if u, w := vectorImageURL(node); u != "" && w >= bestW {
			best, bestW = u, w
		}
	})
	return best
}

func photoURLFromAny(v any) string {
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if strings.HasPrefix(strings.ToLower(s), "http") && looksLikeImageURL(s) {
			return s
		}
		return ""
	case map[string]any:
		if u, _ := vectorImageURL(t); u != "" {
			return u
		}
		for _, key := range []string{
			"url", "rootUrl", "src", "displayImage", "imageUrl", "pictureUrl",
		} {
			if s := strField(t, key); strings.HasPrefix(strings.ToLower(s), "http") {
				if looksLikeImageURL(s) || strings.Contains(s, "media.licdn.com") {
					return s
				}
			}
		}
		// Nested displayImageReference / vectorImage paths.
		for _, key := range []string{
			"vectorImage", "displayImageReference", "displayImageReferenceResolutionResult",
			"profilePicture", "nonEntityProfilePicture", "detailData",
		} {
			if nested, ok := t[key].(map[string]any); ok {
				if u := photoURLFromAny(nested); u != "" {
					return u
				}
			}
		}
		if attrs, ok := t["attributes"].([]any); ok {
			for _, a := range attrs {
				if u := photoURLFromAny(a); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

// vectorImageURL builds rootUrl + largest artifact path segment (LinkedIn CDN).
// Dash search often returns rootUrl="" and a FULL https URL in
// fileIdentifyingUrlPathSegment — treat that as the photo URL.
func vectorImageURL(m map[string]any) (url string, width int) {
	// Either this map IS a vectorImage, or it contains one.
	vi := m
	if nested, ok := m["vectorImage"].(map[string]any); ok {
		vi = nested
	}
	root := strField(vi, "rootUrl")
	arts, _ := vi["artifacts"].([]any)
	bestSeg := ""
	bestW := 0
	for _, a := range arts {
		am, ok := a.(map[string]any)
		if !ok {
			continue
		}
		seg := strField(am, "fileIdentifyingUrlPathSegment")
		if seg == "" {
			continue
		}
		w := 0
		switch x := am["width"].(type) {
		case float64:
			w = int(x)
		case int:
			w = x
		}
		if w >= bestW {
			bestW = w
			bestSeg = seg
		}
	}
	if bestSeg == "" {
		if strings.HasPrefix(strings.ToLower(root), "http") {
			return root, 0
		}
		return "", 0
	}
	// Absolute segment (common in EntityResultViewModel cards).
	if strings.HasPrefix(strings.ToLower(bestSeg), "http") {
		return bestSeg, bestW
	}
	if root == "" {
		return "", 0
	}
	// rootUrl usually ends with / ; segment is relative path.
	u := root + bestSeg
	if !strings.HasPrefix(strings.ToLower(u), "http") {
		return "", 0
	}
	return u, bestW
}

func looksLikeImageURL(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "media.licdn.com") ||
		strings.Contains(low, "profile-displayphoto") ||
		strings.Contains(low, "/image/") ||
		strings.HasSuffix(low, ".jpg") ||
		strings.HasSuffix(low, ".jpeg") ||
		strings.HasSuffix(low, ".png") ||
		strings.Contains(low, "dms/image")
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
			// Prefer the row that has a photo if we see a duplicate.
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
