package watcher_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
)

func TestCompetitorPollUsesCommentsNotEmployees(t *testing.T) {
	// Feed returns one activity URN; comments return an external buyer + a staffer.
	// Messy socialDetail wrapper must normalize to bare ugcPost/activity for comments API.
	feedBody := `{"elements":[{"updateMetadata":{"urn":"urn:li:fs_socialDetail:urn:li:activity:999001"},"socialDetail":{"urn":"urn:li:fsd_socialDetail:(urn:li:activity:999001,urn:li:activity:999001,urn:li:highlightedReply:-)"},"actor":{"firstName":"Prabhav","lastName":"Jain","publicIdentifier":"prabhav","occupation":"CEO at 11x"}}]}`
	commentsBody := `{
	  "elements": [
	    {
	      "commentary": "Interested — does this integrate with Salesforce?",
	      "commenter": {
	        "firstName": "Alice",
	        "lastName": "Buyer",
	        "publicIdentifier": "alice-buyer",
	        "occupation": "VP Sales at Acme"
	      }
	    },
	    {
	      "commentary": "Thanks for the support!",
	      "commenter": {
	        "firstName": "Greg",
	        "lastName": "Walder",
	        "publicIdentifier": "greg-11x",
	        "occupation": "VP Sales at 11x"
	      }
	    }
	  ]
	}`

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/feed/" || r.URL.Path == "/feed" {
			h := make(http.Header)
			h.Add("Set-Cookie", `JSESSIONID=ajax:CSRF; Path=/`)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: h, Request: r}, nil
		}
		if strings.Contains(r.URL.Path, "/feed/updates") || strings.Contains(r.URL.RawQuery, "companyUniversalName") {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(feedBody)), Header: make(http.Header), Request: r}, nil
		}
		if strings.Contains(r.URL.Path, "comments") || strings.Contains(r.URL.RawQuery, "comments") {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(commentsBody)), Header: make(http.Header), Request: r}, nil
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header), Request: r}, nil
	})

	acct := voyager.NewAccount("t", "cookie", voyager.DefaultAccountLimits())
	p := watcher.VoyagerPoller{Transport: transport}
	findings, err := p.Poll(context.Background(), acct, signalstore.WatcherJob{
		ID:        "j1",
		JobKind:   signalstore.JobCompetitorPosts,
		TargetURL: "https://www.linkedin.com/company/11x-ai",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("want 1 warm commenter (Alice), got %d: %+v", len(findings), findings)
	}
	if !strings.Contains(findings[0].PersonName, "Alice") {
		t.Fatalf("want Alice, got %q", findings[0].PersonName)
	}
	if findings[0].SignalKind != signalstore.KindCompetitorEngagement {
		t.Fatalf("kind=%s", findings[0].SignalKind)
	}
	// Must not include CEO Prabhav from the feed actor scrape.
	for _, f := range findings {
		if strings.Contains(f.PersonName, "Prabhav") || strings.Contains(f.PersonName, "Greg") {
			t.Fatalf("competitor staff leaked into findings: %+v", f)
		}
	}
}
