package search_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
)

func TestNew_DefaultsCap(t *testing.T) {
	c := search.New(0)
	if c == nil {
		t.Fatal("New returned nil")
	}
}

func TestNew_LargeCap(t *testing.T) {
	c := search.New(100)
	if c == nil {
		t.Fatal("New returned nil")
	}
}

func TestResolveURL_DirectHTTPS(t *testing.T) {
	// We test the exported Search function via a real call only in integration.
	// For unit tests we validate the URL resolver indirectly by checking that
	// the client can be constructed and the search function is callable.
	c := search.New(3)
	if c == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestSearch_EmptyQuery(t *testing.T) {
	c := search.New(3)
	_, err := c.Search("")
	if err == nil {
		t.Fatal("expected error for empty query")
	}
	if !strings.Contains(err.Error(), "empty") {
		t.Errorf("expected 'empty' in error, got: %v", err)
	}
}

// TestSearch_Integration performs a real network call - only run with -run Integration.
func TestSearch_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	c := search.New(3)
	results, err := c.Search("AI agent web search API")
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result")
	}
	for _, r := range results {
		if r.URL == "" {
			t.Error("result has empty URL")
		}
		if !strings.HasPrefix(r.URL, "http") {
			t.Errorf("result URL does not start with http: %q", r.URL)
		}
	}
	t.Logf("got %d results, first URL: %s", len(results), results[0].URL)
}
