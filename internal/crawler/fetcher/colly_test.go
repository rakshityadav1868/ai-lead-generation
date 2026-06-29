package fetcher

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

func TestCollyFetcherAuth(t *testing.T) {
	// Start a test server that records the headers and cookies it receives
	var receivedAuthHeader string
	var receivedSessionCookie string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuthHeader = r.Header.Get("Authorization")
		if cookie, err := r.Cookie("session_token"); err == nil {
			receivedSessionCookie = cookie.Value
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body><h1>Private Dashboard</h1><a href="/logout">Logout</a></body></html>`))
	}))
	defer ts.Close()

	// Build CrawlConfig with auth credentials
	cfg := config.CrawlConfig{
		StartURL: ts.URL,
		Profile: config.CrawlProfile{
			Name:     "test",
			MaxPages: 10,
			MaxDepth: 2,
		},
		RequestTimeout: 5 * time.Second,
		MaxConcurrency: 1,
		AuthHeaders: map[string]string{
			"Authorization": "Bearer super-secret-token",
		},
		AuthCookies: map[string]string{
			"session_token": "user-session-12345",
		},
	}.WithDefaults()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	fetcher, err := NewCollyFetcher(cfg, logger)
	if err != nil {
		t.Fatalf("failed to create colly fetcher: %v", err)
	}

	var visited []string
	err = fetcher.Crawl(context.Background(), []string{ts.URL}, func(raw types.RawPage) {
		visited = append(visited, raw.URL)
	})
	if err != nil {
		t.Errorf("crawl failed: %v", err)
	}

	// Verify that custom headers and cookies were received by the server
	if receivedAuthHeader != "Bearer super-secret-token" {
		t.Errorf("expected Authorization header 'Bearer super-secret-token', got %q", receivedAuthHeader)
	}
	if receivedSessionCookie != "user-session-12345" {
		t.Errorf("expected session_token cookie 'user-session-12345', got %q", receivedSessionCookie)
	}
}
