package voyager

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	voyagerBase = "https://www.linkedin.com"
	defaultUA   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36"
)

// HTTPClient is a minimal Voyager HTTP client bound to one account's li_at.
// Endpoint paths are best-effort reverse engineering; tests inject Transport.
type HTTPClient struct {
	http    *http.Client
	account *Account
	base    string

	mu             sync.Mutex
	bootstraped    bool
	consecutive302 int // soft-disable after repeated session rejects
}

// Account returns the bound paced account (for search-budget checks).
func (c *HTTPClient) Account() *Account {
	if c == nil {
		return nil
	}
	return c.account
}

// NewHTTPClient builds a client for account. Custom transport is for tests.
func NewHTTPClient(account *Account, transport http.RoundTripper) *HTTPClient {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{
		Timeout: 45 * time.Second,
		Jar:     jar,
		// Never auto-follow redirects for API calls - LinkedIn uses 302 → login
		// when the session/CSRF is wrong; we need to see that status.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if transport != nil {
		c.Transport = transport
	}
	return &HTTPClient{http: c, account: account, base: voyagerBase}
}

// EnsureSession plants li_at and bootstraps JSESSIONID/csrf once per client.
func (c *HTTPClient) EnsureSession(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.account == nil || strings.TrimSpace(c.account.LiAt) == "" {
		return fmt.Errorf("voyager: no account cookie")
	}
	if c.bootstraped && c.account.CSRF(time.Now()) != "" {
		c.plantLiAt()
		return nil
	}
	if tok := c.account.CSRF(time.Now()); tok != "" {
		c.plantLiAt()
		c.plantJSESSIONID(tok)
		c.bootstraped = true
		return nil
	}

	c.plantLiAt()

	// Bootstrap client MAY follow redirects (login→feed cookie minting).
	// API client (c.http) must not follow redirects.
	boot := &http.Client{
		Timeout:   45 * time.Second,
		Jar:       c.http.Jar,
		Transport: c.http.Transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return http.ErrUseLastResponse
			}
			// Keep li_at on redirects.
			req.Header.Set("User-Agent", defaultUA)
			return nil
		},
	}

	// Bootstrap = one human-like open of /feed (NOT a 1s multi-hit burst - flag risk).
	// Full 45-90s safe pace applies here and to every real API GetJSON after.
	slog.Info("voyager session bootstrap",
		"account", c.account.ID,
		"note", "single /feed open for CSRF - safe pace, no rapid login spam",
	)

	if err := c.account.Pace(ctx, rand.New(rand.NewSource(time.Now().UnixNano()))); err != nil {
		return err
	}

	csrf := ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/feed/", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Cookie", "li_at="+c.account.LiAt)

	resp, err := boot.Do(req)
	if !c.account.IsHardStopped(time.Now()) {
		c.account.RecordSuccess(time.Now())
	}
	if err == nil {
		for _, ck := range resp.Cookies() {
			if strings.EqualFold(ck.Name, "JSESSIONID") {
				csrf = strings.Trim(ck.Value, `"`)
			}
		}
		if csrf == "" {
			csrf = jsessionFromHeaders(resp.Header)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if csrf == "" {
			csrf = c.readJSESSIONIDFromJar()
		}
	}

	if csrf == "" {
		// Prefer synthetic ajax token over extra LinkedIn hits during login.
		csrf = fmt.Sprintf("ajax:%d", time.Now().UnixNano()/1e6)
		slog.Info("voyager bootstrap using synthetic csrf",
			"account", c.account.ID,
			"note", "no JSESSIONID from /feed - ajax token fallback (no extra hits)",
		)
	}

	c.account.SetCSRF(csrf, time.Now())
	c.plantJSESSIONID(csrf)
	c.bootstraped = true
	return nil
}

func jsessionFromHeaders(h http.Header) string {
	for _, line := range h.Values("Set-Cookie") {
		// JSESSIONID="ajax:123"; Path=/
		if !strings.Contains(strings.ToUpper(line), "JSESSIONID=") {
			continue
		}
		part := line
		if i := strings.Index(strings.ToUpper(part), "JSESSIONID="); i >= 0 {
			part = part[i+len("JSESSIONID="):]
		}
		if j := strings.Index(part, ";"); j >= 0 {
			part = part[:j]
		}
		return strings.Trim(part, `"`)
	}
	return ""
}

func (c *HTTPClient) readJSESSIONIDFromJar() string {
	u, _ := url.Parse(c.base)
	for _, ck := range c.http.Jar.Cookies(u) {
		if strings.EqualFold(ck.Name, "JSESSIONID") {
			return strings.Trim(ck.Value, `"`)
		}
	}
	return ""
}

func (c *HTTPClient) plantLiAt() {
	u, _ := url.Parse(c.base)
	c.http.Jar.SetCookies(u, []*http.Cookie{
		{Name: "li_at", Value: c.account.LiAt, Path: "/", Domain: ".linkedin.com"},
	})
}

func (c *HTTPClient) plantJSESSIONID(csrf string) {
	u, _ := url.Parse(c.base)
	c.http.Jar.SetCookies(u, []*http.Cookie{
		{Name: "JSESSIONID", Value: csrf, Path: "/", Domain: ".linkedin.com"},
	})
}

// GetJSON performs an authenticated GET and returns status, location, body.
// Every call paces on the account (inter-GET gap + daily HTTP budget) so multi-request
// jobs cannot burst faster than a human session.
func (c *HTTPClient) GetJSON(ctx context.Context, path string) (status int, location string, body []byte, err error) {
	// Bootstrap (if needed) paces/counts its own hits; then we pace again for this API GET.
	if err := c.EnsureSession(ctx); err != nil {
		return 0, "", nil, err
	}
	if c.account != nil {
		if err := c.account.Pace(ctx, rand.New(rand.NewSource(time.Now().UnixNano()))); err != nil {
			return 0, "", nil, err
		}
	}
	u := path
	if strings.HasPrefix(path, "/") {
		u = c.base + path
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, "", nil, err
	}
	c.applyHeaders(req)

	// Short path label for logs (avoid dumping full query strings every time).
	logPath := path
	if i := strings.Index(logPath, "?"); i > 0 && i < 80 {
		logPath = logPath[:i] + "?…"
	} else if len(logPath) > 96 {
		logPath = logPath[:93] + "…"
	}
	slog.Info("voyager HTTP request", "account", accountID(c), "path", logPath)

	resp, err := c.http.Do(req)
	if err != nil {
		// Network error still burns a slot so we do not tight-loop.
		if c.account != nil && !c.account.IsHardStopped(time.Now()) {
			c.account.RecordSuccess(time.Now())
		}
		return 0, "", nil, err
	}
	defer resp.Body.Close()
	body, _ = io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	loc := resp.Header.Get("Location")
	if loc == "" {
		loc = resp.Request.URL.String()
	}

	for _, ck := range resp.Cookies() {
		if strings.EqualFold(ck.Name, "JSESSIONID") {
			tok := strings.Trim(ck.Value, `"`)
			c.account.SetCSRF(tok, time.Now())
			c.plantJSESSIONID(tok)
		}
	}

	if ClassifyHTTPError(resp.StatusCode, loc, string(body)) {
		c.account.HardStop(time.Now())
		return resp.StatusCode, loc, body, fmt.Errorf("voyager: hard-stop status=%d loc=%s", resp.StatusCode, loc)
	}
	// Successful or soft-failed HTTP (non hard-stop) consumes one daily GET.
	if c.account != nil && !c.account.IsHardStopped(time.Now()) {
		c.account.RecordSuccess(time.Now())
	}
	if resp.StatusCode == 302 || resp.StatusCode == 303 || resp.StatusCode == 307 {
		// Likely expired session - clear CSRF; after 2× 302 soft-disable (don't burn day).
		c.mu.Lock()
		c.bootstraped = false
		c.consecutive302++
		n302 := c.consecutive302
		c.mu.Unlock()
		c.account.SetCSRF("", time.Time{})
		if n302 >= 2 && c.account != nil {
			c.account.SoftDisable(time.Now(), 2*time.Hour)
			slog.Warn("voyager soft-disabled account after repeated 302",
				"account", accountID(c), "consecutive_302", n302,
				"note", "refresh li_at in Settings; avoids burning daily budget")
		}
		return resp.StatusCode, loc, body, fmt.Errorf("voyager: redirect status=%d (session expired or endpoint rejected; refresh li_at) loc=%s", resp.StatusCode, loc)
	}
	// Reset 302 streak on non-redirect responses.
	c.mu.Lock()
	c.consecutive302 = 0
	c.mu.Unlock()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return resp.StatusCode, loc, body, fmt.Errorf("voyager: forbidden status=%d (cookie/csrf rejected or endpoint wrong) loc=%s body=%q", resp.StatusCode, loc, truncateBody(body, 120))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, loc, body, fmt.Errorf("voyager: http %d body=%q", resp.StatusCode, truncateBody(body, 120))
	}
	return resp.StatusCode, loc, body, nil
}

func (c *HTTPClient) applyHeaders(req *http.Request) {
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept", "application/vnd.linkedin.normalized+json+2.1")
	req.Header.Set("x-restli-protocol-version", "2.0.0")
	req.Header.Set("X-RestLi-Protocol-Version", "2.0.0")
	req.Header.Set("Referer", c.base+"/feed/")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	csrf := ""
	if c.account != nil {
		csrf = c.account.CSRF(time.Now())
	}
	if csrf != "" {
		req.Header.Set("csrf-token", csrf)
		req.Header.Set("Csrf-Token", csrf)
	}

	parts := []string{}
	if c.account != nil && c.account.LiAt != "" {
		parts = append(parts, "li_at="+c.account.LiAt)
	}
	if csrf != "" {
		parts = append(parts, `JSESSIONID="`+csrf+`"`)
	}
	if len(parts) > 0 {
		req.Header.Set("Cookie", strings.Join(parts, "; "))
	}
}

func truncateBody(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func accountID(c *HTTPClient) string {
	if c == nil || c.account == nil {
		return ""
	}
	return c.account.ID
}

// CompanyUpdatesPath builds a company feed path from a LinkedIn company URL,
// universal name slug, or free-text name (slugified).
func CompanyUpdatesPath(companyURLOrSlug string) string {
	slug := CompanyUniversalName(companyURLOrSlug)
	return "/voyager/api/feed/updates?companyUniversalName=" + url.QueryEscape(slug) +
		"&q=companyFeedByUniversalName&moduleKey=member-share&count=10&start=0"
}

// CompanyProfilePath resolves organization metadata by universal name.
func CompanyProfilePath(companyURLOrSlug string) string {
	slug := CompanyUniversalName(companyURLOrSlug)
	return "/voyager/api/organization/companies?decorationId=com.linkedin.voyager.deco.organization.web.WebFullCompanyMain-12&q=universalName&universalName=" +
		url.QueryEscape(slug)
}

// SearchPostsPath is a keyword post search path (best-effort).
// Uses QueryEscape for keyword segments (spaces/operators).
func SearchPostsPath(keyword string) string {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		kw = "sales"
	}
	// LinkedIn cluster search expects keywords inside the query() blob; escape carefully.
	enc := url.QueryEscape(kw)
	enc = strings.ReplaceAll(enc, "+", "%20")
	return "/voyager/api/search/dash/clusters?decorationId=com.linkedin.voyager.dash.deco.search.SearchClusterCollection-165&origin=GLOBAL_SEARCH_HEADER&q=all&query=(keywords:" +
		enc + ",flagshipSearchIntent:SEARCH_SRP,queryParameters:(resultType:List(CONTENT)),includeFiltersInResponse:false)&count=10&start=0"
}

// SearchPeoplePath is a people type search (use sparingly - one page only).
func SearchPeoplePath(keyword string) string {
	return SearchPeoplePathPaged(keyword, "", 0, 5, nil)
}

// SearchPeoplePathWithFilter adds optional queryParameters filters, e.g.
// recentlyChangedJobs:List(true) or activelyHiring:List(true).
// count is capped at 5 to stay non-aggressive.
func SearchPeoplePathWithFilter(keyword, extraFilter string) string {
	return SearchPeoplePathPaged(keyword, extraFilter, 0, 5, nil)
}

// SearchPeoplePathPaged is people search with start offset for variety across jobs
// (same keyword at start=0 always returns the same top profiles).
//
// geoIDs are LinkedIn geoUrn numeric IDs (e.g. 103644278 = United States).
// When set, they are applied as geoUrn:List(...) and origin switches to
// FACETED_SEARCH so results are NOT the cookie account's local "suggestions"
// (GLOBAL_SEARCH_HEADER personalizes heavily to the login region).
func SearchPeoplePathPaged(keyword, extraFilter string, start, count int, geoIDs []string) string {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		kw = "VP Sales"
	}
	if count <= 0 || count > 10 {
		count = 5
	}
	if start < 0 {
		start = 0
	}
	// Cap pagination depth so we do not crawl deep (flag risk).
	if start > 40 {
		start = 40
	}
	enc := url.QueryEscape(kw)
	enc = strings.ReplaceAll(enc, "+", "%20")
	filters := "resultType:List(PEOPLE)"
	if ef := strings.TrimSpace(extraFilter); ef != "" {
		filters = filters + "," + ef
	}
	// Geo is mandatory for non-local ICP: without it LinkedIn returns people
	// near the cookie account (India backups → Jaipur "VP Sales" spam).
	if geo := formatGeoUrnList(geoIDs); geo != "" {
		filters = filters + "," + geo
	}
	origin := "GLOBAL_SEARCH_HEADER"
	if len(geoIDs) > 0 || strings.TrimSpace(extraFilter) != "" {
		// Faceted search respects filters; header search injects local recommendations.
		origin = "FACETED_SEARCH"
	}
	return fmt.Sprintf(
		"/voyager/api/search/dash/clusters?decorationId=com.linkedin.voyager.dash.deco.search.SearchClusterCollection-165&origin=%s&q=all&query=(keywords:%s,flagshipSearchIntent:SEARCH_SRP,queryParameters:(%s),includeFiltersInResponse:false)&count=%d&start=%d",
		origin, enc, filters, count, start,
	)
}

// formatGeoUrnList builds geoUrn:List(id1,id2,…) for queryParameters.
func formatGeoUrnList(geoIDs []string) string {
	var ids []string
	seen := map[string]struct{}{}
	for _, id := range geoIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		// Accept bare numeric or full urn:li:geo:ID
		if strings.HasPrefix(id, "urn:li:geo:") {
			id = strings.TrimPrefix(id, "urn:li:geo:")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return ""
	}
	// Cap geos so the query string stays small.
	if len(ids) > 6 {
		ids = ids[:6]
	}
	return "geoUrn:List(" + strings.Join(ids, ",") + ")"
}

// JobSearchPath is a hiring signal path (best-effort).
func JobSearchPath(keyword string) string {
	if strings.TrimSpace(keyword) == "" {
		keyword = "sales"
	}
	enc := url.QueryEscape(keyword)
	enc = strings.ReplaceAll(enc, "+", "%20")
	return "/voyager/api/voyagerJobsDashJobCards?decorationId=com.linkedin.voyager.dash.deco.jobs.search.JobSearchCardsCollection-174&count=10&q=jobSearch&query=(keywords:" +
		enc + ",locationUnion:(geoId:92000000),sortBy:R)"
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// CompanyUniversalName normalizes a LinkedIn company URL, slug, or free-text
// name into a universalName-style slug.
func CompanyUniversalName(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, "/")
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	lower := strings.ToLower(s)
	if i := strings.Index(lower, "/company/"); i >= 0 {
		rest := s[i+len("/company/"):]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			rest = rest[:j]
		}
		s = rest
	}
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	s = nonSlug.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

// IsLikelyCompanyURL reports whether the seed looks like a LinkedIn company page.
func IsLikelyCompanyURL(raw string) bool {
	l := strings.ToLower(raw)
	return strings.Contains(l, "linkedin.com/company/") || strings.Contains(l, "/company/")
}

// IsBootstrapError reports session/cookie bootstrap failures (retry other account).
func IsBootstrapError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "bootstrap failed") ||
		strings.Contains(s, "no account cookie") ||
		strings.Contains(s, "session expired") ||
		strings.Contains(s, "forbidden status=401") ||
		strings.Contains(s, "forbidden status=403")
}
