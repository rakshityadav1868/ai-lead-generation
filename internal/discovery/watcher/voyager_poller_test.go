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

func TestVoyagerPollerPainPostAuthors(t *testing.T) {
	body := `{
	  "elements": [
	    {
	      "firstName": "Ada",
	      "lastName": "Lovelace",
	      "publicIdentifier": "ada-lovelace",
	      "occupation": "VP Engineering",
	      "companyName": "Analytical Engines",
	      "commentary": "can't find enough leads"
	    }
	  ]
	}`
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/feed/" || r.URL.Path == "/feed" {
			h := make(http.Header)
			h.Add("Set-Cookie", `JSESSIONID=ajax:TESTCSRF123; Path=/`)
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader("<html>ok</html>")),
				Header:     h,
				Request:    r,
			}, nil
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
		ID: "j1", JobKind: signalstore.JobPainKeywords, TargetKeyword: "can't find leads",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d", len(findings))
	}
	if findings[0].PersonName != "Ada Lovelace" {
		t.Fatalf("name=%q", findings[0].PersonName)
	}
	if findings[0].SignalKind != signalstore.KindPainPost {
		t.Fatalf("kind=%q", findings[0].SignalKind)
	}
}

func TestVoyagerPollerHardStopOn429(t *testing.T) {
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/feed/" || r.URL.Path == "/feed" {
			h := make(http.Header)
			h.Add("Set-Cookie", `JSESSIONID=ajax:CSRF; Path=/`)
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader("ok")),
				Header:     h,
				Request:    r,
			}, nil
		}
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

// entityPeopleBody is a minimal dash search payload: real /in/ profile, ICP title,
// but NO job-change and NO funding language in title/summary.
const entityPeopleBody = `{
  "data": {},
  "included": [
    {
      "$type": "com.linkedin.voyager.dash.search.EntityResultViewModel",
      "title": {"text": "Alice Buyer"},
      "primarySubtitle": {"text": "VP Sales at Acme"},
      "secondarySubtitle": {"text": "San Francisco"},
      "summary": {"text": "Helping B2B teams grow outbound."},
      "navigationUrl": "https://www.linkedin.com/in/alice-buyer-vp?miniProfileUrn=urn:li:fs_miniProfile:x"
    }
  ]
}`

func bootstrapThenJSON(body string) roundTripFunc {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/feed/" || r.URL.Path == "/feed" {
			h := make(http.Header)
			h.Add("Set-Cookie", `JSESSIONID=ajax:TESTCSRF; Path=/`)
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader("<html>ok</html>")),
				Header:     h,
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	}
}

// TestVoyagerPollerJobChangeDoesNotForgeSnippet drives shipped VoyagerPoller.Poll
// for job_change: real API body without join language must NOT get a forged
// "recently changed jobs" TextSnippet (that used to defeat EvaluateBuyer).
func TestVoyagerPollerJobChangeDoesNotForgeSnippet(t *testing.T) {
	acct := voyager.NewAccount("t", "TEST_LI_AT", voyager.DefaultAccountLimits())
	p := watcher.VoyagerPoller{Transport: bootstrapThenJSON(entityPeopleBody)}
	findings, err := p.Poll(context.Background(), acct, signalstore.WatcherJob{
		ID: "jc1", JobKind: signalstore.JobJobChange,
		TargetKeyword: "VP Sales",
		ICPTitles:     []string{"VP Sales"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) == 0 {
		t.Fatal("expected parse of EntityResultViewModel person")
	}
	for _, f := range findings {
		low := strings.ToLower(f.TextSnippet + " " + f.PersonTitle)
		if strings.Contains(low, "recently changed jobs") || strings.Contains(low, "new role signal") {
			t.Fatalf("poller must not forge job-change snippet: %+v", f)
		}
		// Real body has no join language → gate must reject.
		ev := signalstore.EvaluateBuyer(
			signalstore.KindJobChange,
			f.PersonName, f.PersonTitle, f.CompanyName, f.PersonLinkedInURL, "",
			f.TextSnippet, "",
			signalstore.ICPCriteria{Titles: []string{"VP Sales"}},
		)
		if ev.Match || ev.Promote {
			t.Fatalf("without real job-change language, buyer gate must fail: %+v eval=%+v", f, ev)
		}
	}
}

// TestVoyagerPollerFundingDoesNotForgeSnippet: funding Poll must not invent
// "Series raise" language when Voyager body has none.
func TestVoyagerPollerFundingDoesNotForgeSnippet(t *testing.T) {
	// Jobs content path may 404; people path returns entityPeopleBody via same transport.
	// Force people path by making first request look like content with empty people,
	// second request same body — poller tries content then people.
	calls := 0
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/feed/" || r.URL.Path == "/feed" {
			h := make(http.Header)
			h.Add("Set-Cookie", `JSESSIONID=ajax:TESTCSRF; Path=/`)
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader("ok")),
				Header:     h,
				Request:    r,
			}, nil
		}
		calls++
		// First content search: empty; subsequent people search: entity card without funding words.
		body := `{"data":{},"included":[]}`
		if calls >= 2 || strings.Contains(r.URL.RawQuery, "PEOPLE") || strings.Contains(r.URL.String(), "PEOPLE") {
			body = entityPeopleBody
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})

	acct := voyager.NewAccount("t", "TEST_LI_AT", voyager.DefaultAccountLimits())
	p := watcher.VoyagerPoller{Transport: transport}
	findings, err := p.Poll(context.Background(), acct, signalstore.WatcherJob{
		ID: "f1", JobKind: signalstore.JobFunding,
		TargetKeyword: "raised Series A",
		ICPTitles:     []string{"VP Sales"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) == 0 {
		t.Fatal("expected person from people fallback")
	}
	for _, f := range findings {
		low := strings.ToLower(f.TextSnippet)
		if strings.Contains(low, "funding / series raise") || strings.Contains(low, "series raise discussion") {
			t.Fatalf("poller must not forge funding snippet: %+v", f)
		}
		if signalstore.LooksLikeFunding(f.TextSnippet, f.PersonTitle) {
			t.Fatalf("fixture has no funding language; LooksLikeFunding should be false: %+v", f)
		}
		ev := signalstore.EvaluateBuyer(
			signalstore.KindFunding,
			f.PersonName, f.PersonTitle, f.CompanyName, f.PersonLinkedInURL, "",
			f.TextSnippet, "",
			signalstore.ICPCriteria{Titles: []string{"VP Sales"}},
		)
		if ev.Match || ev.Promote {
			t.Fatalf("without real funding language, buyer gate must fail: %+v eval=%+v", f, ev)
		}
	}
}

// TestVoyagerPollerRealFundingLanguageSurvives: when Voyager returns real raise text,
// snippet is preserved and EvaluateBuyer can match an ICP title.
func TestVoyagerPollerRealFundingLanguageSurvives(t *testing.T) {
	body := `{
	  "data": {},
	  "included": [
	    {
	      "$type": "com.linkedin.voyager.dash.search.EntityResultViewModel",
	      "title": {"text": "Eve Raise"},
	      "primarySubtitle": {"text": "Head of Growth"},
	      "summary": {"text": "We raised our Series A to scale outbound GTM."},
	      "navigationUrl": "https://www.linkedin.com/in/eve-raise-growth"
	    }
	  ]
	}`
	acct := voyager.NewAccount("t", "TEST_LI_AT", voyager.DefaultAccountLimits())
	p := watcher.VoyagerPoller{Transport: bootstrapThenJSON(body)}
	// Hit people path directly via JobFunding empty content → people (same body always).
	findings, err := p.Poll(context.Background(), acct, signalstore.WatcherJob{
		ID: "f2", JobKind: signalstore.JobFunding, ICPTitles: []string{"Head of Growth"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) == 0 {
		t.Fatal("expected finding")
	}
	f := findings[0]
	if !signalstore.LooksLikeFunding(f.TextSnippet, f.PersonTitle) {
		t.Fatalf("real Series A summary must count as funding: snip=%q", f.TextSnippet)
	}
	ev := signalstore.EvaluateBuyer(
		signalstore.KindFunding,
		f.PersonName, f.PersonTitle, f.CompanyName, f.PersonLinkedInURL, "",
		f.TextSnippet, "",
		signalstore.ICPCriteria{Titles: []string{"Head of Growth"}},
	)
	if !ev.Match || !ev.Promote {
		t.Fatalf("real funding + ICP title should promote: %+v", ev)
	}
}
