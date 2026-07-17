package clay_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestPeopleFilters_MapsInvalidIndustries(t *testing.T) {
	exp := &clay.ExportRequest{
		Titles:           []string{"VP Sales", "Director of Sales", "Head of Sales"},
		Industries:       []string{"SaaS", "Developer Tools", "Ai Infrastructure", "Mlops"},
		Regions:          []string{"United States", "United Kingdom"},
		CompanySizes:     []string{"SMB", "Mid Market"},
		EmployeeMin:      20,
		EmployeeMax:      500,
		JobChangeMaxDays: 150,
	}
	f := clay.PeopleFiltersForTest(exp)
	inds, _ := f["company_industries_include"].([]string)
	if len(inds) == 0 {
		t.Fatalf("expected mapped industries, got filters=%v", f)
	}
	for _, ind := range inds {
		if ind == "SaaS" || ind == "Developer Tools" || ind == "Ai Infrastructure" {
			t.Fatalf("unmapped industry leaked: %q in %v", ind, inds)
		}
	}
	titles, _ := f["job_title_keywords"].([]string)
	if len(titles) == 0 {
		t.Fatal("missing titles")
	}
	// Job-change window in months (150d → 5)
	months, ok := f["current_role_max_months_since_start_date"].(int)
	if !ok || months < 3 || months > 6 {
		t.Fatalf("expected ~5 months job-change filter, got %v (%T)", f["current_role_max_months_since_start_date"], f["current_role_max_months_since_start_date"])
	}
	// Sales ICP should exclude engineering noise
	if excl, _ := f["job_title_exclude_keywords"].([]string); len(excl) == 0 {
		t.Fatalf("expected exclude keywords for sales ICP: %v", f)
	}
	countries, _ := f["location_countries_include"].([]string)
	if len(countries) == 0 {
		t.Fatalf("missing countries: %v", f)
	}
	sizes, _ := f["company_sizes"].([]string)
	if len(sizes) == 0 {
		t.Fatalf("missing sizes: %v", f)
	}
}

func TestLinkedInPublicID_AndPhotoURL(t *testing.T) {
	id := clay.LinkedInPublicIDForTest("https://www.linkedin.com/in/jane-doe-123/")
	if id != "jane-doe-123" {
		t.Fatalf("slug=%q", id)
	}
	// Same resolver for job_change and Matches your ICP (hiring).
	photo := clay.PhotoURLFromLinkedInForTest("https://www.linkedin.com/in/jane-doe-123/", nil)
	if !strings.Contains(photo, "unavatar.io/linkedin/jane-doe-123") {
		t.Fatalf("photo=%q", photo)
	}
	// Nested Clay photo field must win over unavatar.
	withPhoto := clay.PhotoURLFromLinkedInForTest("https://www.linkedin.com/in/jane-doe-123/", map[string]any{
		"profile": map[string]any{"photo_url": "https://media.licdn.com/dms/image/example.jpg"},
	})
	if withPhoto != "https://media.licdn.com/dms/image/example.jpg" {
		t.Fatalf("nested photo=%q", withPhoto)
	}
}

func TestTitleMatchesICP_SalesRejectsCTO(t *testing.T) {
	sales := []string{"VP Sales", "Director of Sales", "Head of Sales"}
	if clay.TitleMatchesICPForTest("Chief Technology Officer", sales) {
		t.Fatal("CTO should not match sales ICP")
	}
	if clay.TitleMatchesICPForTest("VP of Engineering", sales) {
		t.Fatal("VP Eng should not match sales ICP")
	}
	if !clay.TitleMatchesICPForTest("Director of Sales", sales) {
		t.Fatal("Director of Sales should match")
	}
	if !clay.TitleMatchesICPForTest("VP Sales, Enterprise", sales) {
		t.Fatal("VP Sales should match")
	}
	if clay.TitleMatchesICPForTest("Chief Talent Officer (CTO)", sales) {
		t.Fatal("talent CTO should not match sales ICP")
	}
}

func TestPeopleFilters_OmitsBadIndustryRatherThan400(t *testing.T) {
	exp := &clay.ExportRequest{
		Titles:     []string{"VP Sales"},
		Industries: []string{"Totally Unknown Vertical XYZ"},
		Regions:    []string{"United States"},
	}
	f := clay.PeopleFiltersForTest(exp)
	if _, ok := f["company_industries_include"]; ok {
		t.Fatalf("should omit unknown industries: %v", f)
	}
}
