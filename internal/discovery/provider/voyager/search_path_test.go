package voyager_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
)

func TestSearchPeoplePathPagedUsesFacetedSearchAndGeo(t *testing.T) {
	path := voyager.SearchPeoplePathPaged(
		"VP Sales",
		"recentlyChangedJobs:List(true)",
		0,
		5,
		[]string{"103644278", "101165590"},
	)
	if !strings.Contains(path, "origin=FACETED_SEARCH") {
		t.Fatalf("want FACETED_SEARCH (not local suggestions), got %s", path)
	}
	if !strings.Contains(path, "geoUrn:List(103644278,101165590)") {
		t.Fatalf("want geoUrn list, got %s", path)
	}
	if !strings.Contains(path, "recentlyChangedJobs:List(true)") {
		t.Fatalf("want job-change filter, got %s", path)
	}
	if strings.Contains(path, "origin=GLOBAL_SEARCH_HEADER") {
		t.Fatal("GLOBAL_SEARCH_HEADER personalizes to cookie locality — must not use with filters")
	}
}

func TestSearchPeoplePathPagedNoGeoUsesHeader(t *testing.T) {
	path := voyager.SearchPeoplePathPaged("VP Sales", "", 0, 5, nil)
	if !strings.Contains(path, "origin=GLOBAL_SEARCH_HEADER") {
		t.Fatalf("empty filter path may use header origin, got %s", path)
	}
}
