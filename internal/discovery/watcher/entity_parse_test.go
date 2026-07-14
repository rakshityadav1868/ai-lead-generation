package watcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestParsePeopleFromEntityResultSample(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "people_search_entity_result.json"))
	if err != nil {
		t.Fatal(err)
	}
	job := signalstore.WatcherJob{JobKind: signalstore.JobHiring, TargetKeyword: "VP Sales"}
	out := parsePeopleFromJSON(body, job, signalstore.KindHiring)
	if len(out) == 0 {
		t.Fatal("expected at least one person from EntityResultViewModel sample")
	}
	for _, f := range out {
		if !strings.Contains(f.PersonLinkedInURL, "/in/") {
			t.Fatalf("bad url %+v", f)
		}
		if strings.EqualFold(f.PersonName, "LinkedIn Member") {
			t.Fatal("headless member must be dropped")
		}
		t.Logf("parsed %s | %s | %s", f.PersonName, f.PersonTitle, f.PersonLinkedInURL)
	}
}
