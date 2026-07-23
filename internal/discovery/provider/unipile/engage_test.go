package unipile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsAnonymized(t *testing.T) {
	cases := []struct {
		p    Profile
		want bool
	}{
		{Profile{Name: "LinkedIn Member", ProviderID: "ACo1"}, true},
		{Profile{Name: "", ProviderID: "ACo1"}, true},
		{Profile{Name: "Jane Doe"}, true}, // no provider id / identifier
		{Profile{Name: "Jane Doe", ProviderID: "ACo1"}, false},
		{Profile{Name: "Jane Doe", PublicIdentifier: "janedoe"}, false},
	}
	for i, c := range cases {
		if got := c.p.IsAnonymized(); got != c.want {
			t.Errorf("case %d: IsAnonymized(%+v) = %v, want %v", i, c.p, got, c.want)
		}
	}
}

func TestEnrichProfile(t *testing.T) {
	var gotSections string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/users/ACoXYZ" {
			t.Errorf("path = %q", r.URL.Path)
		}
		gotSections = r.URL.Query().Get("linkedin_sections")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"provider_id":"ACoXYZ","name":"Ada L","headline":"VP Data","location":"Berlin, Germany","summary":"..."}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.EnrichProfile(context.Background(), "acc", "ACoXYZ")
	if err != nil {
		t.Fatalf("EnrichProfile: %v", err)
	}
	if got.Location != "Berlin, Germany" || got.Headline != "VP Data" {
		t.Errorf("profile = %+v", got)
	}
	if gotSections != "*" {
		t.Errorf("linkedin_sections = %q, want *", gotSections)
	}
}

func TestPostComments_ExtractsActorsAndDropsAnon(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/posts/post1/comments" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[
			{"text":"great","author":{"provider_id":"ACoA","name":"Ann"}},
			{"text":"agree","user":{"provider_id":"ACoB","name":"Bo"}},
			{"text":"hi","author":{"name":"LinkedIn Member","provider_id":"ACoC"}},
			{"text":"dup","from":{"provider_id":"ACoA","name":"Ann again"}}
		],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.PostComments(context.Background(), "acc", "post1", 25)
	if err != nil {
		t.Fatalf("PostComments: %v", err)
	}
	// Ann + Bo; LinkedIn Member dropped; Ann dedup'd.
	if len(got) != 2 {
		t.Fatalf("got %d engagers, want 2: %+v", len(got), got)
	}
	if got[0].ProviderID != "ACoA" || got[1].ProviderID != "ACoB" {
		t.Errorf("engagers = %+v", got)
	}
}

func TestPostReactions_InlineActor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Reactor returned inline (no nested key).
		_, _ = w.Write([]byte(`{"items":[
			{"reaction_type":"LIKE","provider_id":"ACoR","name":"Rae","headline":"Head of Growth"}
		],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.PostReactions(context.Background(), "acc", "post9", 25)
	if err != nil {
		t.Fatalf("PostReactions: %v", err)
	}
	if len(got) != 1 || got[0].ProviderID != "ACoR" || got[0].Headline != "Head of Growth" {
		t.Fatalf("reactions = %+v", got)
	}
}

func TestListProfilePosts(t *testing.T) {
	var gotIsCompany string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/users/acme/posts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		gotIsCompany = r.URL.Query().Get("is_company")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[
			{"id":"p1","share_url":"https://li/p1"},
			{"social_id":"p2"},
			{"id":"p3"}
		],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.ListProfilePosts(context.Background(), "acc", "acme", true, 5)
	if err != nil {
		t.Fatalf("ListProfilePosts: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d posts, want 3", len(got))
	}
	if gotIsCompany != "true" {
		t.Errorf("is_company = %q", gotIsCompany)
	}
}

func TestListProfilePosts_LimitTruncates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"p1"},{"id":"p2"},{"id":"p3"},{"id":"p4"},{"id":"p5"},{"id":"p6"}],"cursor":null}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.ListProfilePosts(context.Background(), "acc", "founder", false, 5)
	if err != nil {
		t.Fatalf("ListProfilePosts: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d, want 5 (limit truncation)", len(got))
	}
}
