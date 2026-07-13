package voyager

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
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
}

// NewHTTPClient builds a client for account. Custom transport is for tests.
func NewHTTPClient(account *Account, transport http.RoundTripper) *HTTPClient {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{
		Timeout: 30 * time.Second,
		Jar:     jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Capture checkpoint redirects without following into login loops.
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	if transport != nil {
		c.Transport = transport
	}
	return &HTTPClient{http: c, account: account, base: voyagerBase}
}

// GetJSON performs an authenticated GET and returns status, location, body.
// On hard-stop responses it calls account.HardStop and returns an error.
func (c *HTTPClient) GetJSON(ctx context.Context, path string) (status int, location string, body []byte, err error) {
	if c.account == nil || strings.TrimSpace(c.account.LiAt) == "" {
		return 0, "", nil, fmt.Errorf("voyager: no account cookie")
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

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer resp.Body.Close()
	body, _ = io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	loc := resp.Header.Get("Location")
	if loc == "" {
		loc = resp.Request.URL.String()
	}
	if ClassifyHTTPError(resp.StatusCode, loc, string(body)) {
		c.account.HardStop(time.Now())
		return resp.StatusCode, loc, body, fmt.Errorf("voyager: hard-stop status=%d loc=%s", resp.StatusCode, loc)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, loc, body, fmt.Errorf("voyager: http %d", resp.StatusCode)
	}
	// Sticky CSRF from Set-Cookie if present.
	for _, ck := range resp.Cookies() {
		if strings.EqualFold(ck.Name, "JSESSIONID") {
			tok := strings.Trim(ck.Value, `"`)
			c.account.SetCSRF(tok, time.Now())
		}
	}
	return resp.StatusCode, loc, body, nil
}

func (c *HTTPClient) applyHeaders(req *http.Request) {
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept", "application/vnd.linkedin.normalized+json+2.1")
	req.Header.Set("x-restli-protocol-version", "2.0.0")
	req.Header.Set("Referer", c.base+"/")
	csrf := c.account.CSRF(time.Now())
	if csrf != "" {
		req.Header.Set("csrf-token", csrf)
	}
	// li_at cookie
	u, _ := url.Parse(c.base)
	c.http.Jar.SetCookies(u, []*http.Cookie{
		{Name: "li_at", Value: c.account.LiAt, Path: "/", Domain: ".linkedin.com"},
	})
	if csrf != "" {
		c.http.Jar.SetCookies(u, []*http.Cookie{
			{Name: "JSESSIONID", Value: `"` + csrf + `"`, Path: "/", Domain: ".linkedin.com"},
		})
	}
}

// CompanyUpdatesPath is the Voyager path for company feed/updates (best-effort).
func CompanyUpdatesPath(companyURLOrSlug string) string {
	slug := companySlug(companyURLOrSlug)
	// organization updates feed — tunable when real cookies are available
	return "/voyager/api/organization/updatesV2?q=organizationalMemberFeed&organizationalMember=" +
		url.QueryEscape("urn:li:fsd_company:" + slug) + "&count=10"
}

// SearchPostsPath is a keyword post search path (best-effort).
func SearchPostsPath(keyword string) string {
	return "/voyager/api/search/dash/clusters?decorationId=com.linkedin.voyager.dash.deco.search.SearchClusterCollection-1&q=all&query=(keywords:" +
		url.QueryEscape(keyword) + ",flagshipSearchIntent:SEARCH_SRP,queryParameters:(resultType:List(CONTENT)))&count=10"
}

// JobSearchPath is a hiring signal path (best-effort).
func JobSearchPath(keyword string) string {
	if keyword == "" {
		keyword = "sales"
	}
	return "/voyager/api/voyagerJobsDashJobCards?decorationId=com.linkedin.voyager.dash.deco.jobs.search.JobSearchCardsCollection-1&count=10&q=jobSearch&query=(keywords:" +
		url.QueryEscape(keyword) + ")"
}

func companySlug(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimSuffix(u, "/")
	if i := strings.LastIndex(u, "/company/"); i >= 0 {
		rest := u[i+len("/company/"):]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	return u
}
