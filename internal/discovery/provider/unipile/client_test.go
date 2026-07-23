package unipile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// newTestClient points a Client at a mock server with credentials set so calls
// pass the Configured() gate.
func newTestClient(baseURL string) *Client {
	return New(baseURL, "test-key")
}

func TestGet_SetsAuthHeaderAndQuery(t *testing.T) {
	var gotKey, gotAccept, gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-API-KEY")
		gotAccept = r.Header.Get("Accept")
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("account_id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	q := url.Values{}
	q.Set("account_id", "acc_123")
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.get(context.Background(), "/api/v1/accounts", q, &out); err != nil {
		t.Fatalf("get: %v", err)
	}
	if gotKey != "test-key" {
		t.Errorf("X-API-KEY = %q, want test-key", gotKey)
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q, want application/json", gotAccept)
	}
	if gotPath != "/api/v1/accounts" {
		t.Errorf("path = %q", gotPath)
	}
	if gotQuery != "acc_123" {
		t.Errorf("account_id = %q, want acc_123", gotQuery)
	}
	if !out.OK {
		t.Errorf("body not decoded: %+v", out)
	}
}

func TestGet_NotConfigured(t *testing.T) {
	c := New("", "") // no DSN, no key
	err := c.get(context.Background(), "/api/v1/accounts", nil, nil)
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestGet_APIErrorParsesMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"errors/invalid_credentials","detail":"bad api key"}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	err := c.get(context.Background(), "/api/v1/accounts", nil, nil)
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("err = %T %v, want *APIError", err, err)
	}
	if ae.Status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", ae.Status)
	}
	if ae.Message != "bad api key" {
		t.Errorf("message = %q, want 'bad api key'", ae.Message)
	}
	if ae.Type != "errors/invalid_credentials" {
		t.Errorf("type = %q", ae.Type)
	}
}

func TestPaginate_FollowsCursorUntilNull(t *testing.T) {
	// Two pages: page 1 returns a cursor, page 2 returns cursor: null.
	var gotCursors []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("cursor")
		gotCursors = append(gotCursors, cursor)
		w.Header().Set("Content-Type", "application/json")
		switch cursor {
		case "":
			_, _ = w.Write([]byte(`{"object":"List","items":[{"id":"a"},{"id":"b"}],"cursor":"CURSOR2"}`))
		case "CURSOR2":
			_, _ = w.Write([]byte(`{"object":"List","items":[{"id":"c"}],"cursor":null}`))
		default:
			t.Errorf("unexpected cursor %q", cursor)
			_, _ = w.Write([]byte(`{"items":[],"cursor":null}`))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	type item struct {
		ID string `json:"id"`
	}
	var all []item
	err := c.paginate(context.Background(), "/api/v1/things", nil, 0, func(items json.RawMessage) (bool, error) {
		var page []item
		if err := json.Unmarshal(items, &page); err != nil {
			return false, err
		}
		all = append(all, page...)
		return false, nil
	})
	if err != nil {
		t.Fatalf("paginate: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("collected %d items, want 3: %+v", len(all), all)
	}
	if len(gotCursors) != 2 || gotCursors[0] != "" || gotCursors[1] != "CURSOR2" {
		t.Errorf("cursors = %v, want ['', 'CURSOR2']", gotCursors)
	}
}

func TestPaginate_StopEarly(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		// Always advertise a next cursor; the callback should stop us anyway.
		_, _ = w.Write([]byte(`{"items":[{"id":"x"}],"cursor":"MORE"}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	err := c.paginate(context.Background(), "/api/v1/things", nil, 5, func(items json.RawMessage) (bool, error) {
		return true, nil // stop after first page
	})
	if err != nil {
		t.Fatalf("paginate: %v", err)
	}
	if calls != 1 {
		t.Errorf("server calls = %d, want 1 (stopped early)", calls)
	}
}

func TestPaginate_RespectsMaxPages(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"x"}],"cursor":"NEVER_ENDS"}`)) // infinite cursor
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	err := c.paginate(context.Background(), "/api/v1/things", nil, 3, func(items json.RawMessage) (bool, error) {
		return false, nil
	})
	if err != nil {
		t.Fatalf("paginate: %v", err)
	}
	if calls != 3 {
		t.Errorf("server calls = %d, want 3 (maxPages cap)", calls)
	}
}

func TestAccounts_And_LinkedInAccountID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/accounts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"AccountList","items":[
			{"id":"acc_msg","type":"MESSENGER","name":"m"},
			{"id":"acc_li","type":"LINKEDIN","name":"Jane"}
		],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	accts, err := c.Accounts(context.Background())
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if len(accts) != 2 {
		t.Fatalf("got %d accounts, want 2", len(accts))
	}
	id, err := c.LinkedInAccountID(context.Background())
	if err != nil {
		t.Fatalf("LinkedInAccountID: %v", err)
	}
	if id != "acc_li" {
		t.Errorf("linkedin account id = %q, want acc_li", id)
	}
}

func TestLinkedInAccountID_NoneConnected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"acc_msg","type":"MESSENGER"}],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	if _, err := c.LinkedInAccountID(context.Background()); err == nil {
		t.Fatal("expected error when no LinkedIn account connected")
	}
}

func TestNewFromEnv(t *testing.T) {
	t.Setenv("UNIPILE_DSN", "https://api49.unipile.com:17990")
	t.Setenv("UNIPILE_API_KEY", "k")
	c, ok := NewFromEnv()
	if !ok {
		t.Fatal("ok = false, want true when both env vars set")
	}
	if !c.Configured() {
		t.Error("client not configured")
	}
	if c.baseURL != "https://api49.unipile.com:17990" {
		t.Errorf("baseURL = %q", c.baseURL)
	}
}

func TestNewFromEnv_BaseURLFallback(t *testing.T) {
	t.Setenv("UNIPILE_DSN", "")
	t.Setenv("UNIPILE_BASE_URL", "https://api1.unipile.com:13111")
	t.Setenv("UNIPILE_API_KEY", "")
	c, ok := NewFromEnv()
	if ok {
		t.Error("ok = true, want false when API key missing")
	}
	if c.baseURL != "https://api1.unipile.com:13111" {
		t.Errorf("baseURL fallback = %q", c.baseURL)
	}
}

func TestNew_TrimsTrailingSlash(t *testing.T) {
	c := New("https://api49.unipile.com:17990/", "k")
	if c.baseURL != "https://api49.unipile.com:17990" {
		t.Errorf("baseURL = %q, want no trailing slash", c.baseURL)
	}
}
