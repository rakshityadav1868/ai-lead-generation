package coresignal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// recentISO returns an ISO date `days` ago — used to make records look "recent".
func recentISO(days int) string {
	return time.Now().AddDate(0, 0, -days).Format("2006-01-02")
}

// newTestServer stands up a fake cdapi v2: /search/es_dsl returns the given IDs,
// /collect/{id} returns the record keyed by id. It also captures the last search
// body so tests can assert the ES-DSL shape.
func newTestServer(t *testing.T, ids []int64, records map[int64]map[string]any, lastBody *map[string]any) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") == "" {
			http.Error(w, "missing apikey", http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/search/es_dsl"):
			if lastBody != nil {
				_ = json.NewDecoder(r.Body).Decode(lastBody)
			}
			_ = json.NewEncoder(w).Encode(ids)
		case strings.Contains(r.URL.Path, "/collect/"):
			parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
			var id int64
			fmt.Sscan(parts[len(parts)-1], &id)
			rec, ok := records[id]
			if !ok {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(rec)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusBadRequest)
		}
	})
	return httptest.NewServer(mux)
}

func TestSearchPeople_TagsJobChange(t *testing.T) {
	var body map[string]any
	srv := newTestServer(t,
		[]int64{1, 2},
		map[int64]map[string]any{
			1: {
				"full_name":                            "Ada Lovelace",
				"linkedin_url":                         "https://linkedin.com/in/ada",
				"active_experience_title":              "VP Sales",
				"experience_change_last_identified_at": recentISO(20), // recent change → SignalJobChange
			},
			2: {
				"full_name":               "Alan Turing",
				"linkedin_url":            "https://linkedin.com/in/alan",
				"active_experience_title": "CTO",
				// no change timestamp, no recently-started roles → no signal
			},
		},
		&body)
	defer srv.Close()

	p := New("test-key", WithBaseURL(srv.URL))
	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.SearchPeople,
		ICP:        provider.ICP{Titles: []string{"VP Sales"}, Industries: []string{"SaaS"}, MaxPeople: 10},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 2 {
		t.Fatalf("expected 2 people, got %d", len(res.People))
	}
	countJobChange := 0
	for _, person := range res.People {
		for _, s := range person.Signals {
			if s.Kind == provider.SignalJobChange {
				countJobChange++
			}
		}
	}
	if countJobChange != 1 {
		t.Fatalf("expected exactly 1 job-change signal (recent-role person only), got %d", countJobChange)
	}
	// The ES-DSL body must carry a bool/filter (ICP filters + recency gate).
	if _, ok := body["query"]; !ok {
		t.Fatalf("search body missing query: %+v", body)
	}
}

func TestFindFunding_TagsFundingWhenRecent(t *testing.T) {
	srv := newTestServer(t,
		[]int64{10, 11},
		map[int64]map[string]any{
			10: {
				"company_name":           "FreshCo",
				"canonical_linkedin_url": "https://linkedin.com/company/freshco",
				"industry":               "SaaS",
				"last_funding_round": map[string]any{
					"type":                   "Series A",
					"announced_date":         recentISO(30), // recent → SignalFunding
					"amount_raised":          float64(5000000),
					"amount_raised_currency": "USD",
				},
			},
			11: {
				"company_name": "StaleCo",
				"last_funding_round": map[string]any{
					"announced_date": recentISO(900), // old → no funding signal
				},
			},
		},
		nil)
	defer srv.Close()

	p := New("test-key", WithBaseURL(srv.URL))
	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.FindFunding,
		ICP:        provider.ICP{Industries: []string{"SaaS"}, MaxCompanies: 10},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.Companies) != 2 {
		t.Fatalf("expected 2 companies, got %d", len(res.Companies))
	}
	funded := 0
	for _, c := range res.Companies {
		for _, s := range c.Signals {
			if s.Kind == provider.SignalFunding {
				funded++
			}
		}
	}
	if funded != 1 {
		t.Fatalf("expected exactly 1 funding signal (recent-round company only), got %d", funded)
	}
}

func TestCollectLimit_RespectsBudget(t *testing.T) {
	ids := []int64{1, 2, 3, 4, 5}
	records := map[int64]map[string]any{}
	for _, id := range ids {
		records[id] = map[string]any{
			"full_name":                fmt.Sprintf("Person %d", id),
			"professional_network_url": fmt.Sprintf("https://linkedin.com/in/p%d", id),
			"active_experience_title":  "VP Sales",
		}
	}
	srv := newTestServer(t, ids, records, nil)
	defer srv.Close()

	p := New("test-key", WithBaseURL(srv.URL))
	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.SearchPeople,
		ICP:        provider.ICP{MaxPeople: 2}, // budget: only 2 collects allowed
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 2 {
		t.Fatalf("expected collect capped at MaxPeople=2, got %d", len(res.People))
	}
	if res.Cost != 2 {
		t.Fatalf("expected cost=2 credits, got %v", res.Cost)
	}
}

func TestFetch_UnsupportedCapability(t *testing.T) {
	p := New("test-key", WithBaseURL("http://unused"))
	_, err := p.Fetch(context.Background(), provider.FetchRequest{Capability: provider.EnrichCompany})
	if err != provider.ErrUnsupported {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
}

func TestFetch_NoKey(t *testing.T) {
	p := New("")
	_, err := p.Fetch(context.Background(), provider.FetchRequest{Capability: provider.SearchPeople})
	if err == nil {
		t.Fatal("expected error when API key is unset")
	}
}
