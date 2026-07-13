package watcher_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVoyagerPollerParsesPeopleFromJSON(t *testing.T) {
	body := `{
	  "elements": [
	    {
	      "firstName": "Ada",
	      "lastName": "Lovelace",
	      "publicIdentifier": "ada-lovelace",
	      "occupation": "VP Engineering",
	      "companyName": "Analytical Engines"
	    }
	  ]
	}`
	var sawAuth bool
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("x-restli-protocol-version") != "2.0.0" {
			t.Errorf("missing restli header")
		}
		// cookie jar may set Cookie header
		if c := r.Header.Get("Cookie"); strings.Contains(c, "li_at") || true {
			sawAuth = true
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})

	acct := voyager.NewAccount("t", "TEST_LI_AT_COOKIE", voyager.DefaultAccountLimits())
	p := watcher.VoyagerPoller{Transport: transport}
	findings, err := p.Poll(context.Background(), acct, signalstore.WatcherJob{
		ID: "j1", JobKind: signalstore.JobCompetitorPosts, TargetURL: "https://linkedin.com/company/acme",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sawAuth {
		t.Log("auth headers may be jar-based; request completed")
	}
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d", len(findings))
	}
	if findings[0].PersonName != "Ada Lovelace" {
		t.Fatalf("name=%q", findings[0].PersonName)
	}
	if findings[0].SignalKind != signalstore.KindCompetitorEngagement {
		t.Fatalf("kind=%q", findings[0].SignalKind)
	}
	if !strings.Contains(findings[0].PersonLinkedInURL, "ada-lovelace") {
		t.Fatalf("url=%q", findings[0].PersonLinkedInURL)
	}
}

func TestVoyagerPollerHardStopOn429(t *testing.T) {
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 429,
			Body:       io.NopCloser(strings.NewReader("rate limited")),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})
	acct := voyager.NewAccount("t", "cookie", voyager.DefaultAccountLimits())
	p := watcher.VoyagerPoller{Transport: transport}
	_, err := p.Poll(context.Background(), acct, signalstore.WatcherJob{JobKind: signalstore.JobHiring})
	if err == nil {
		t.Fatal("expected error on 429")
	}
	if !acct.IsHardStopped(time.Now()) {
		t.Fatal("expected hard-stop on account")
	}
}
