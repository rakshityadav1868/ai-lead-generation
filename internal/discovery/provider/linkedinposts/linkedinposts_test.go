package linkedinposts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// fakeApify routes run-sync calls by actor slug in the path, returning canned
// dataset rows per actor.
func fakeApify(t *testing.T, byActor map[string][]map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for actor, rows := range byActor {
			if strings.Contains(r.URL.Path, actor) {
				_ = json.NewEncoder(w).Encode(rows)
				return
			}
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	}))
}

func TestCompetitorEngagers_TagsSignalPost(t *testing.T) {
	// company-posts returns the post row (skipped) plus reaction/comment rows.
	srv := fakeApify(t, map[string][]map[string]any{
		"company-posts": {
			{
				"type":        "post",
				"linkedinUrl": "https://linkedin.com/posts/gojiberry-1",
				"content":     "our new feature",
				"author":      map[string]any{"name": "Gojiberry", "linkedinUrl": "https://linkedin.com/company/gojiberry"},
			},
			{
				"reactionType": "LIKE",
				"postId":       "gojiberry-1",
				"actor":        map[string]any{"name": "Buyer One", "linkedinUrl": "https://linkedin.com/in/buyer1", "position": "VP Sales at Foo"},
			},
			{
				"type":        "comment",
				"commentText": "how much is it?",
				"author":      map[string]any{"name": "Buyer Two", "linkedinUrl": "https://linkedin.com/in/buyer2", "position": "Head of Growth"},
			},
		},
	})
	defer srv.Close()

	p := New("tok", WithBaseURL(srv.URL), WithCompanyPostsActor("acme~company-posts"))

	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.FindLinkedInSignals,
		ICP:        provider.ICP{CompetitorURLs: []string{"https://linkedin.com/company/gojiberry"}},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 2 {
		t.Fatalf("expected 2 engagers (post author skipped), got %d", len(res.People))
	}
	for _, person := range res.People {
		if len(person.Signals) == 0 || person.Signals[0].Kind != provider.SignalPost {
			t.Fatalf("engager %q missing SignalPost: %+v", person.FullName, person.Signals)
		}
	}
}

func TestPainPostAuthors_TagsSignalPost(t *testing.T) {
	srv := fakeApify(t, map[string][]map[string]any{
		"post-search": {
			{
				"type":        "post",
				"linkedinUrl": "https://linkedin.com/posts/pain-1",
				"content":     "struggling to find enough qualified leads for our SaaS",
				"author": map[string]any{
					"name":        "Founder Person",
					"linkedinUrl": "https://linkedin.com/in/founder",
					"info":        "Founder at Bar",
				},
			},
		},
	})
	defer srv.Close()

	p := New("tok", WithBaseURL(srv.URL), WithPostSearchActor("acme~post-search"))

	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.FindLinkedInSignals,
		ICP:        provider.ICP{Keywords: []string{"can't find leads"}},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 1 {
		t.Fatalf("expected 1 author, got %d", len(res.People))
	}
	if res.People[0].Signals[0].Kind != provider.SignalPost {
		t.Fatalf("author missing SignalPost: %+v", res.People[0].Signals)
	}
}

func TestSearchQueries_TruncatesAndDrops(t *testing.T) {
	long := strings.Repeat("a", 120)
	got := searchQueries([]string{"  ", "hiring sdr", long})
	if len(got) != 2 {
		t.Fatalf("expected 2 queries (blank dropped), got %d: %v", len(got), got)
	}
	if len(got[1]) != maxSearchQueryLen {
		t.Fatalf("expected long query truncated to %d, got %d", maxSearchQueryLen, len(got[1]))
	}
}

func TestGateByICP_KeepsMatchesAndUnknowns(t *testing.T) {
	people := []provider.Person{
		{FullName: "A", Title: "VP Sales"},             // matches
		{FullName: "B", Headline: "Software Engineer"}, // no match → dropped
		{FullName: "C"}, // no title info → kept
	}
	got := gateByICP(people, provider.ICP{Titles: []string{"VP Sales"}})
	if len(got) != 2 {
		t.Fatalf("expected 2 kept (match + unknown), got %d", len(got))
	}
}

func TestFetch_NoTokenContributesNothing(t *testing.T) {
	p := New("")
	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.FindLinkedInSignals,
		ICP:        provider.ICP{CompetitorURLs: []string{"x"}},
	})
	if err != nil {
		t.Fatalf("expected nil error for unconfigured provider, got %v", err)
	}
	if len(res.People) != 0 {
		t.Fatalf("expected no people, got %d", len(res.People))
	}
}

func TestFetch_UnsupportedCapability(t *testing.T) {
	p := New("tok")
	_, err := p.Fetch(context.Background(), provider.FetchRequest{Capability: provider.SearchPeople})
	if err != provider.ErrUnsupported {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
}
