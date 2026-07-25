package watcher

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestPostPermalink(t *testing.T) {
	got := postPermalink("urn:li:activity:7476261771201376256")
	want := "https://www.linkedin.com/feed/update/urn:li:activity:7476261771201376256"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestParseCommentPeopleSetsPostSourceNotCompany(t *testing.T) {
	body := []byte(`{
	  "elements": [{
	    "commentary": "How much does this cost for our sales team?",
	    "commenter": {
	      "firstName": "Saksham",
	      "lastName": "Singh",
	      "publicIdentifier": "singhsaksham",
	      "occupation": "GTM @ Rippling"
	    }
	  }]
	}`)
	job := signalstore.WatcherJob{
		JobKind:   signalstore.JobCompetitorPosts,
		TargetURL: "https://www.linkedin.com/company/apolloio/",
	}
	out := parseCommentPeople(body, job, "urn:li:activity:7476261771201376256")
	if len(out) == 0 {
		t.Fatal("want at least 1 commenter")
	}
	wantPost := "https://www.linkedin.com/feed/update/urn:li:activity:7476261771201376256"
	ok := false
	for _, f := range out {
		if f.SourceURL == job.TargetURL {
			t.Fatalf("must not use company page as source, got %q", f.SourceURL)
		}
		if f.SourceURL == wantPost && strings.Contains(strings.ToLower(f.PersonLinkedInURL), "singhsaksham") {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("expected Saksham with post permalink %s in %#v", wantPost, out)
	}
}
