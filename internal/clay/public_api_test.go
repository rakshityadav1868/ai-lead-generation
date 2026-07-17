package clay_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestPublicClient_SearchPeople_MapsRealRecords(t *testing.T) {
	var createHits, runHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("clay-api-key") != "test-key" {
			http.Error(w, `{"message":"Authentication required"}`, 401)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/me":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user": map[string]any{"id": "u1", "name": "Test"}, "workspace": map[string]any{"id": "w1"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/search/filters-mode":
			createHits++
			_ = json.NewEncoder(w).Encode(map[string]string{"search_id": "search_abc"})
		case r.Method == http.MethodPost && r.URL.Path == "/search/filters-mode/search_abc/run":
			runHits++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"has_more": false,
				"data": []map[string]any{
					{
						"name":                       "Jane Doe",
						"url":                        "https://www.linkedin.com/in/janedoe",
						"latest_experience_title":    "CTO",
						"latest_experience_company":  "Example Corp",
						"latest_experience_start_date": "2026-05-01",
						"email":                      "jane@example.com",
					},
					{
						"first_name":                  "John",
						"last_name":                   "Smith",
						"url":                         "https://www.linkedin.com/in/johnsmith",
						"latest_experience_title":     "VP Engineering",
						"latest_experience_company":   "Acme Labs",
						"latest_experience_start_date": "2026-06-01",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	pc := clay.NewPublicClient("test-key")
	pc.Base = srv.URL
	pc.HTTP = srv.Client()

	if err := pc.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	exp := &clay.ExportRequest{
		Titles:           []string{"CTO", "VP Engineering"},
		Industries:       []string{"Software Development"},
		Regions:          []string{"United States"},
		JobChangeMaxDays: 150,
		MaxLeads:         30,
		// Single kind keeps this unit test to one free search.
		Queries: []clay.SignalQuery{{SignalKind: "job_change"}},
	}
	leads, err := pc.SearchPeople(t.Context(), exp, 30)
	if err != nil {
		t.Fatal(err)
	}
	// First pass + optional deficit-fill walks can issue multiple free searches.
	if createHits < 1 || runHits < 1 {
		t.Fatalf("hits create=%d run=%d", createHits, runHits)
	}
	if len(leads) != 2 {
		t.Fatalf("want 2 real leads, got %d", len(leads))
	}
	if leads[0].SignalKind != "job_change" {
		t.Fatalf("kind %s", leads[0].SignalKind)
	}
	if leads[0].Name != "Jane Doe" || leads[0].Email != "jane@example.com" {
		t.Fatalf("lead0: %+v", leads[0])
	}
	if leads[0].LinkedInURL == "" || leads[0].CompanyName != "Example Corp" {
		t.Fatalf("lead0 missing fields: %+v", leads[0])
	}
	if leads[1].Name != "John Smith" {
		t.Fatalf("lead1: %+v", leads[1])
	}
}

func TestPublicClient_Ping_AuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"message":"Authentication required"}`))
	}))
	t.Cleanup(srv.Close)
	pc := clay.NewPublicClient("bad")
	pc.Base = srv.URL
	pc.HTTP = srv.Client()
	if err := pc.Ping(t.Context()); err == nil {
		t.Fatal("expected auth error")
	}
}
