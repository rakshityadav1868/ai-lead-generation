package unipile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// mockUnipile routes the handful of endpoints the adapter touches.
func mockUnipile(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		p := r.URL.Path
		switch {
		case p == "/api/v1/accounts":
			_, _ = w.Write([]byte(`{"items":[{"id":"acc_li","type":"LINKEDIN"}],"cursor":null}`))
		case p == "/api/v1/linkedin/search/parameters":
			_, _ = w.Write([]byte(`{"items":[{"id":"LOC1","title":"United States"}]}`))
		case p == "/api/v1/linkedin/search":
			_, _ = w.Write([]byte(`{"items":[{"provider_id":"ACo1","name":"Vera VP","headline":"VP Sales","location":"NYC"}],"cursor":null}`))
		case strings.HasSuffix(p, "/posts"):
			_, _ = w.Write([]byte(`{"items":[{"id":"post1"}],"cursor":null}`))
		case strings.HasSuffix(p, "/comments"):
			_, _ = w.Write([]byte(`{"items":[{"author":{"provider_id":"ACoE","name":"Ed Engager","headline":"Director"}}],"cursor":null}`))
		case strings.HasSuffix(p, "/reactions"):
			_, _ = w.Write([]byte(`{"items":[],"cursor":null}`))
		case strings.HasPrefix(p, "/api/v1/users/"):
			_, _ = w.Write([]byte(`{"provider_id":"ACoP","name":"Pat Person","headline":"Head of RevOps","location":"Austin"}`))
		default:
			t.Errorf("unexpected path %q", p)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
}

func newTestProvider(baseURL string) *Provider {
	return NewProvider(New(baseURL, "k"))
}

func TestProvider_Capabilities(t *testing.T) {
	p := newTestProvider("http://x")
	caps := p.Capabilities()
	want := map[provider.Capability]bool{
		provider.SearchPeople:        true,
		provider.EnrichPerson:        true,
		provider.FindLinkedInSignals: true,
	}
	if len(caps) != len(want) {
		t.Fatalf("caps = %v", caps)
	}
	for _, c := range caps {
		if !want[c] {
			t.Errorf("unexpected capability %q", c)
		}
	}
}

func TestProvider_SearchPeople(t *testing.T) {
	srv := mockUnipile(t)
	defer srv.Close()
	p := newTestProvider(srv.URL)

	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.SearchPeople,
		ICP: provider.ICP{
			Titles:    []string{"VP Sales"},
			Locations: []string{"United States"},
			MaxPeople: 50,
		},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 1 || res.People[0].FullName != "Vera VP" {
		t.Fatalf("people = %+v", res.People)
	}
	if res.People[0].Title != "VP Sales" || res.People[0].Location != "NYC" {
		t.Errorf("person = %+v", res.People[0])
	}
}

func TestProvider_EnrichPerson(t *testing.T) {
	srv := mockUnipile(t)
	defer srv.Close()
	p := newTestProvider(srv.URL)

	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.EnrichPerson,
		ICP:        provider.ICP{PersonURLs: []string{"https://www.linkedin.com/in/patperson/"}},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 1 || res.People[0].FullName != "Pat Person" {
		t.Fatalf("people = %+v", res.People)
	}
}

func TestProvider_FindSignals(t *testing.T) {
	srv := mockUnipile(t)
	defer srv.Close()
	p := newTestProvider(srv.URL)

	res, err := p.Fetch(context.Background(), provider.FetchRequest{
		Capability: provider.FindLinkedInSignals,
		ICP:        provider.ICP{CompetitorURLs: []string{"https://www.linkedin.com/company/acme/"}},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(res.People) != 1 || res.People[0].FullName != "Ed Engager" {
		t.Fatalf("people = %+v", res.People)
	}
	if len(res.People[0].Signals) != 1 || res.People[0].Signals[0].Kind != provider.SignalPost {
		t.Errorf("signals = %+v", res.People[0].Signals)
	}
}

func TestProvider_NotConfigured(t *testing.T) {
	p := NewProvider(New("", "")) // no creds
	_, err := p.Fetch(context.Background(), provider.FetchRequest{Capability: provider.SearchPeople})
	if err == nil {
		t.Fatal("expected error when not configured")
	}
}

func TestProvider_ImplementsInterface(t *testing.T) {
	var _ provider.Provider = (*Provider)(nil)
}

func TestIdentifierFromURL(t *testing.T) {
	cases := map[string]string{
		"https://www.linkedin.com/in/satyanadella/":  "satyanadella",
		"https://linkedin.com/company/acme?trk=x":     "acme",
		"linkedin.com/in/jane-doe-123":                 "jane-doe-123",
		"ACoAAB123":                                    "ACoAAB123",
		"janedoe":                                      "janedoe",
	}
	for in, want := range cases {
		if got := identifierFromURL(in); got != want {
			t.Errorf("identifierFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}
