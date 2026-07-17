// Package unipile implements LinkedIn outbound via the Unipile HTTP API
// (https://developer.unipile.com) - no chromedp, no li_at on our server for sends.
package unipile

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is a thin Unipile REST client. BaseURL is the DSN, e.g.
// https://api1.unipile.com:13111 (no trailing slash). Auth is X-API-KEY.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// NewClient builds a client. baseURL and apiKey must be non-empty.
func NewClient(baseURL, apiKey string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return &Client{
		BaseURL: baseURL,
		APIKey:  strings.TrimSpace(apiKey),
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// APIError is a non-2xx Unipile response.
type APIError struct {
	Status  int
	Body    string
	Type    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("unipile: HTTP %d: %s", e.Status, e.Message)
	}
	if e.Body != "" {
		return fmt.Sprintf("unipile: HTTP %d: %s", e.Status, truncate(e.Body, 300))
	}
	return fmt.Sprintf("unipile: HTTP %d", e.Status)
}

// Profile is the subset of UserProfile we need for invites / relation checks.
type Profile struct {
	ProviderID       string `json:"provider_id"`
	PublicIdentifier string `json:"public_identifier"`
	IsRelationship   bool   `json:"is_relationship"`
	NetworkDistance  string `json:"network_distance"`
	Invitation       *struct {
		Type   string `json:"type"`
		Status string `json:"status"`
	} `json:"invitation"`
}

// GetProfile resolves a public LinkedIn slug or provider_id to a full profile
// (no heavy linkedin_sections - keeps rate limits happy).
func (c *Client) GetProfile(ctx context.Context, accountID, identifier string) (*Profile, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, fmt.Errorf("unipile: empty profile identifier")
	}
	q := url.Values{}
	q.Set("account_id", accountID)
	path := "/api/v1/users/" + url.PathEscape(identifier) + "?" + q.Encode()
	var p Profile
	if err := c.doJSON(ctx, http.MethodGet, path, nil, "application/json", &p); err != nil {
		return nil, err
	}
	if p.ProviderID == "" {
		return nil, fmt.Errorf("unipile: profile %q missing provider_id", identifier)
	}
	return &p, nil
}

// InviteRequest is POST /api/v1/users/invite.
type InviteRequest struct {
	ProviderID string `json:"provider_id"`
	AccountID  string `json:"account_id"`
	Message    string `json:"message,omitempty"`
}

// SendInvite posts a connection invitation.
func (c *Client) SendInvite(ctx context.Context, req InviteRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodPost, "/api/v1/users/invite", body, "application/json", nil)
}

// Account is GET /api/v1/accounts/{id} (health).
type Account struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Status string `json:"status"` // OK, CREDENTIALS, ERROR, …
	Name   string `json:"name"`
}

// GetAccount fetches account status for Health checks.
func (c *Client) GetAccount(ctx context.Context, accountID string) (*Account, error) {
	var a Account
	path := "/api/v1/accounts/" + url.PathEscape(accountID)
	if err := c.doJSON(ctx, http.MethodGet, path, nil, "application/json", &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// StartChat opens (or reuses) a 1:1 chat and sends the first text.
// Unipile expects multipart/form-data for POST /chats.
func (c *Client) StartChat(ctx context.Context, accountID, attendeeProviderID, text string) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("account_id", accountID)
	_ = w.WriteField("attendees_ids", attendeeProviderID)
	_ = w.WriteField("text", text)
	if err := w.Close(); err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodPost, "/api/v1/chats", buf.Bytes(), w.FormDataContentType(), nil)
}

// HostedAuthRequest creates a Hosted Auth Wizard link so the end user can
// connect LinkedIn without ever seeing Unipile API keys.
// POST /api/v1/hosted/accounts/link
type HostedAuthRequest struct {
	Type               string   `json:"type"` // create | reconnect
	Providers          []string `json:"providers"`
	APIURL             string   `json:"api_url"`
	ExpiresOn          string   `json:"expiresOn"` // ISO8601
	NotifyURL          string   `json:"notify_url,omitempty"`
	Name               string   `json:"name,omitempty"` // our user_id
	SuccessRedirectURL string   `json:"success_redirect_url,omitempty"`
	FailureRedirectURL string   `json:"failure_redirect_url,omitempty"`
	ReconnectAccount   string   `json:"reconnect_account,omitempty"`
}

// HostedAuthResponse is the wizard URL to open for the user.
type HostedAuthResponse struct {
	Object string `json:"object"`
	URL    string `json:"url"`
}

// PatchAccountProxy asks Unipile for a residential proxy in the user's country
// (or inferred from their IP). Each LinkedIn account must keep its own exit
// location - never one shared IP for every tenant.
func (c *Client) PatchAccountProxy(ctx context.Context, accountID, country, clientIP string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return fmt.Errorf("unipile: account id required for proxy patch")
	}
	body := map[string]string{}
	if cc := strings.ToUpper(strings.TrimSpace(country)); len(cc) == 2 {
		body["country"] = cc
	}
	if ip := strings.TrimSpace(clientIP); ip != "" {
		body["ip"] = ip
	}
	if len(body) == 0 {
		return nil // nothing to pin; Unipile default (often near connect-time IP) stays
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	path := "/api/v1/accounts/" + url.PathEscape(accountID)
	return c.doJSON(ctx, http.MethodPatch, path, raw, "application/json", nil)
}

// CreateHostedAuthLink asks Unipile for a one-time LinkedIn connect URL.
func (c *Client) CreateHostedAuthLink(ctx context.Context, req HostedAuthRequest) (*HostedAuthResponse, error) {
	if req.Type == "" {
		req.Type = "create"
	}
	if len(req.Providers) == 0 {
		req.Providers = []string{"LINKEDIN"}
	}
	if req.APIURL == "" {
		req.APIURL = c.BaseURL
	}
	if req.ExpiresOn == "" {
		req.ExpiresOn = time.Now().UTC().Add(45 * time.Minute).Format(time.RFC3339)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	var out HostedAuthResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/hosted/accounts/link", body, "application/json", &out); err != nil {
		return nil, err
	}
	if strings.TrimSpace(out.URL) == "" {
		return nil, fmt.Errorf("unipile: empty hosted auth url")
	}
	return &out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body []byte, contentType string, out any) error {
	if c == nil || c.APIKey == "" || c.BaseURL == "" {
		return fmt.Errorf("unipile: client not configured")
	}
	u := c.BaseURL + path
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-KEY", c.APIKey)
	req.Header.Set("Accept", "application/json")
	if contentType != "" && body != nil {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("unipile: request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		ae := &APIError{Status: resp.StatusCode, Body: string(raw)}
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
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("unipile: decode: %w", err)
	}
	return nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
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

// PublicIdentifier extracts the LinkedIn vanity slug from a profile URL or bare slug.
// e.g. https://www.linkedin.com/in/satyanadella/ → satyanadella
func PublicIdentifier(profileURL string) string {
	s := strings.TrimSpace(profileURL)
	if s == "" {
		return ""
	}
	// Already a provider_id (ACo…) - pass through.
	if strings.HasPrefix(s, "ACo") {
		return s
	}
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "www.")
	// linkedin.com/in/slug or linkedin.com/in/slug/...
	if i := strings.Index(strings.ToLower(s), "linkedin.com/in/"); i >= 0 {
		rest := s[i+len("linkedin.com/in/"):]
		rest = strings.Split(rest, "?")[0]
		rest = strings.Split(rest, "#")[0]
		rest = strings.Trim(rest, "/")
		if slash := strings.Index(rest, "/"); slash >= 0 {
			rest = rest[:slash]
		}
		return rest
	}
	// Bare slug
	s = strings.Trim(s, "/")
	if !strings.Contains(s, "/") && !strings.Contains(s, " ") {
		return s
	}
	return ""
}
