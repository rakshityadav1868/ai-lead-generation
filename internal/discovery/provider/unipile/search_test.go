package unipile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalize_BuildsURLAndName(t *testing.T) {
	rp := rawProfile{
		FirstName:        "Ada",
		LastName:         "Lovelace",
		PublicIdentifier: "adalovelace",
		Occupation:       "Head of Data",
		City:             "London",
		Country:          "UK",
	}
	got := rp.normalize()
	if got.Name != "Ada Lovelace" {
		t.Errorf("name = %q", got.Name)
	}
	if got.LinkedInURL != "https://www.linkedin.com/in/adalovelace" {
		t.Errorf("url = %q", got.LinkedInURL)
	}
	if got.Headline != "Head of Data" {
		t.Errorf("headline = %q", got.Headline)
	}
	if got.Location != "London, UK" {
		t.Errorf("location = %q", got.Location)
	}
}

func TestNormalize_PrefersExplicitURLAndName(t *testing.T) {
	rp := rawProfile{
		Name:        "Grace Hopper",
		ProfileURL:  "https://linkedin.com/in/grace",
		Location:    "Arlington, VA",
		ProviderID:  "ACoXYZ",
	}
	got := rp.normalize()
	if got.LinkedInURL != "https://linkedin.com/in/grace" {
		t.Errorf("url = %q", got.LinkedInURL)
	}
	if got.DedupeKey() != "ACoXYZ" {
		t.Errorf("dedupe key = %q", got.DedupeKey())
	}
}

func TestSearchPeople_RequestAndDedup(t *testing.T) {
	var gotBodies []map[string]any
	var gotAccount, gotLimit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/linkedin/search" {
			t.Errorf("path = %q", r.URL.Path)
		}
		gotAccount = r.URL.Query().Get("account_id")
		gotLimit = r.URL.Query().Get("limit")
		raw, _ := io.ReadAll(r.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		gotBodies = append(gotBodies, b)

		w.Header().Set("Content-Type", "application/json")
		cursor, _ := b["cursor"].(string)
		switch cursor {
		case "":
			// page 1: two profiles, one of which is excluded
			_, _ = w.Write([]byte(`{"items":[
				{"provider_id":"ACo1","name":"Alice","headline":"VP Sales"},
				{"provider_id":"ACoDUP","name":"Dup","headline":"x"}
			],"cursor":"C2"}`))
		case "C2":
			// page 2: a duplicate of ACo1 and a new profile
			_, _ = w.Write([]byte(`{"items":[
				{"provider_id":"ACo1","name":"Alice again"},
				{"provider_id":"ACo9","name":"Bob","headline":"Head of Ops"}
			],"cursor":null}`))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.SearchPeople(context.Background(), PeopleSearchParams{
		AccountID:   "acc_li",
		Keywords:    "revenue operations",
		LocationIDs: []string{"103644278"},
		Limit:       25,
		MaxPages:    5,
		ExcludeKeys: map[string]struct{}{"ACoDUP": {}},
	})
	if err != nil {
		t.Fatalf("SearchPeople: %v", err)
	}
	// ACoDUP excluded, ACo1 deduped across pages → Alice + Bob.
	if len(got) != 2 {
		t.Fatalf("got %d profiles, want 2: %+v", len(got), got)
	}
	if got[0].ProviderID != "ACo1" || got[1].ProviderID != "ACo9" {
		t.Errorf("unexpected profiles: %+v", got)
	}
	if gotAccount != "acc_li" || gotLimit != "25" {
		t.Errorf("query account=%q limit=%q", gotAccount, gotLimit)
	}
	// Body carried the classic/people filter + resolved location IDs.
	b0 := gotBodies[0]
	if b0["api"] != "classic" || b0["category"] != "people" || b0["keywords"] != "revenue operations" {
		t.Errorf("body = %+v", b0)
	}
	if locs, ok := b0["location"].([]any); !ok || len(locs) != 1 || locs[0] != "103644278" {
		t.Errorf("location in body = %v", b0["location"])
	}
}

func TestSearchPeople_MaxResultsStopsPaging(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		// Every page yields one new profile and always a next cursor.
		id := "ACo" + string(rune('A'+calls))
		_, _ = w.Write([]byte(`{"items":[{"provider_id":"` + id + `","name":"P"}],"cursor":"more"}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.SearchPeople(context.Background(), PeopleSearchParams{
		AccountID:  "a",
		Keywords:   "x",
		MaxResults: 3,
		MaxPages:   50,
	})
	if err != nil {
		t.Fatalf("SearchPeople: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d, want 3 (MaxResults cap)", len(got))
	}
	if calls != 3 {
		t.Errorf("server calls = %d, want 3", calls)
	}
}

func TestSearchPosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &b)
		if b["category"] != "posts" {
			t.Errorf("category = %v, want posts", b["category"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[
			{"id":"post1","share_url":"https://li/1","author":{"provider_id":"ACoAuth"}},
			{"social_id":"post2"}
		],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	posts, err := c.SearchPosts(context.Background(), PostSearchParams{AccountID: "a", Keywords: "cant find leads", Limit: 4})
	if err != nil {
		t.Fatalf("SearchPosts: %v", err)
	}
	if len(posts) != 2 {
		t.Fatalf("got %d posts, want 2", len(posts))
	}
	if posts[0].ID != "post1" || posts[0].Author != "ACoAuth" {
		t.Errorf("post0 = %+v", posts[0])
	}
	if posts[1].ID != "post2" {
		t.Errorf("post1 = %+v", posts[1])
	}
}

func TestResolveLocationIDs(t *testing.T) {
	var gotKeywords []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/linkedin/search/parameters" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("type") != "LOCATION" {
			t.Errorf("type = %q", r.URL.Query().Get("type"))
		}
		gotKeywords = append(gotKeywords, r.URL.Query().Get("keywords"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"ID_` + r.URL.Query().Get("keywords")[:2] + `","title":"x"}]}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	ids, err := c.ResolveLocationIDs(context.Background(), "acc", []string{"United States", "London"}, 1)
	if err != nil {
		t.Fatalf("ResolveLocationIDs: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("got %d ids, want 2: %v", len(ids), ids)
	}
	if len(gotKeywords) != 2 || gotKeywords[0] != "United States" {
		t.Errorf("keywords = %v", gotKeywords)
	}
}
