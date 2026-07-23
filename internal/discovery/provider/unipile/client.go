// Package unipile is the discovery-side client for the Unipile HTTP API
// (https://developer.unipile.com). Unipile owns the LinkedIn network layer:
// every people/post search, profile view, and post-engager lookup goes through
// it, so discovery never touches li_at cookies, browsers, or proxies.
//
// This client is deliberately self-contained (stdlib only) and independent of
// the outbound client in internal/linkedin/unipile. Discovery and outbound are
// different concerns with different call shapes (discovery needs cursor-based
// pagination; outbound does not), and keeping them separate means an outbound
// change can never break the discovery path. Each provider in this tree already
// rolls its own HTTP client for the same reason.
//
// Later PRs build people/post search, profile enrichment, and post-engager
// lookups on top of the primitives here (get / paginate / Accounts).
package unipile

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// defaultTimeout bounds a single HTTP round-trip. Unipile proxies a live
// LinkedIn call on its side, so this is generous relative to a plain REST API.
const defaultTimeout = 60 * time.Second

// defaultMaxPages caps cursor-following so a runaway or hostile cursor loop can
// never page forever. Callers that need deeper paging pass an explicit maximum
// (the discovery engine's deep-paging limit is 5 pages / 250 results).
const defaultMaxPages = 20

// Client is a thin, self-contained Unipile REST client. BaseURL is the account
// DSN (e.g. https://api49.unipile.com:17990, no trailing slash); auth is the
// X-API-KEY header. If Unipile's custom DSN port is blocked on your network,
// point BaseURL at port 443 and append ?port=XXXXX per Unipile's docs — this
// client passes BaseURL through untouched, so that works with no code change.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient injects an *http.Client (tests, custom transport/timeout).
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithTimeout overrides the default per-request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.http.Timeout = d
		}
	}
}

// New builds a Client from an explicit DSN + API key. Both must be non-empty for
// calls to succeed; a client built with either missing returns ErrNotConfigured
// on first use so wiring can register it unconditionally and stay inert without
// credentials (matching the rest of the provider tree).
func New(dsn, apiKey string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(dsn), "/"),
		apiKey:  strings.TrimSpace(apiKey),
		http:    &http.Client{Timeout: defaultTimeout},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// NewFromEnv builds a Client from UNIPILE_DSN (falling back to UNIPILE_BASE_URL)
// and UNIPILE_API_KEY — the same variables the outbound path reads, so a single
// set of credentials serves both. The second return reports whether both were
// present; callers use it to decide whether to register the provider.
func NewFromEnv(opts ...Option) (*Client, bool) {
	dsn := strings.TrimSpace(os.Getenv("UNIPILE_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("UNIPILE_BASE_URL"))
	}
	key := strings.TrimSpace(os.Getenv("UNIPILE_API_KEY"))
	return New(dsn, key, opts...), dsn != "" && key != ""
}

// Configured reports whether the client has both a DSN and an API key.
func (c *Client) Configured() bool {
	return c != nil && c.baseURL != "" && c.apiKey != ""
}

// ErrNotConfigured is returned when a call is made without a DSN + API key.
var ErrNotConfigured = fmt.Errorf("unipile: client not configured (set UNIPILE_DSN + UNIPILE_API_KEY)")

// APIError is a non-2xx Unipile response, with the vendor's error fields parsed
// out when present so logs carry a useful message rather than a raw body.
type APIError struct {
	Status  int
	Type    string
	Message string
	Body    string
}

func (e *APIError) Error() string {
	switch {
	case e.Message != "":
		return fmt.Sprintf("unipile: HTTP %d: %s", e.Status, e.Message)
	case e.Body != "":
		return fmt.Sprintf("unipile: HTTP %d: %s", e.Status, truncate(e.Body, 300))
	default:
		return fmt.Sprintf("unipile: HTTP %d", e.Status)
	}
}

// get performs a GET against path (e.g. "/api/v1/accounts") with query params q
// and decodes the JSON response into out (may be nil to discard). It sets the
// X-API-KEY header and maps any non-2xx status to *APIError.
func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if !c.Configured() {
		return ErrNotConfigured
	}
	u := c.baseURL + path
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("unipile: build request: %w", err)
	}
	req.Header.Set("X-API-KEY", c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("unipile: request %s: %w", path, err)
	}
	defer resp.Body.Close()
	// Cap the read so a pathological response can't exhaust memory.
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parseAPIError(resp.StatusCode, raw)
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("unipile: decode %s: %w", path, err)
	}
	return nil
}

// listPage is the shape every Unipile list/search endpoint returns: a typed
// object marker, the page of items, and a cursor to fetch the next page. A null
// or absent cursor (decoded here as "") marks the last page.
type listPage struct {
	Object string          `json:"object"`
	Items  json.RawMessage `json:"items"`
	Cursor string          `json:"cursor"`
}

// paginate walks a cursor-paginated endpoint. It GETs path with q, calls fn with
// each page's raw items, then follows the response cursor until it is empty, fn
// asks to stop, or maxPages is reached (defaultMaxPages when maxPages <= 0). The
// cursor is passed back via the "cursor" query parameter, per Unipile's API.
//
// fn receives the raw items JSON so callers decode into whatever concrete type
// the endpoint returns; returning stop=true ends paging early (e.g. once a
// per-run limit is hit).
func (c *Client) paginate(
	ctx context.Context,
	path string,
	q url.Values,
	maxPages int,
	fn func(items json.RawMessage) (stop bool, err error),
) error {
	if maxPages <= 0 {
		maxPages = defaultMaxPages
	}
	// Copy so we never mutate the caller's url.Values across pages.
	params := url.Values{}
	for k, vs := range q {
		params[k] = append([]string(nil), vs...)
	}
	for page := 0; page < maxPages; page++ {
		var lp listPage
		if err := c.get(ctx, path, params, &lp); err != nil {
			return err
		}
		if len(lp.Items) > 0 {
			stop, err := fn(lp.Items)
			if err != nil {
				return err
			}
			if stop {
				return nil
			}
		}
		if strings.TrimSpace(lp.Cursor) == "" {
			return nil // last page
		}
		params.Set("cursor", lp.Cursor)
	}
	return nil
}

func parseAPIError(status int, raw []byte) error {
	ae := &APIError{Status: status, Body: string(raw)}
	var parsed struct {
		Type    string `json:"type"`
		Title   string `json:"title"`
		Detail  string `json:"detail"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		ae.Type = parsed.Type
		ae.Message = firstNonEmpty(parsed.Detail, parsed.Message, parsed.Title)
	}
	return ae
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if t := strings.TrimSpace(s); t != "" {
			return t
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
