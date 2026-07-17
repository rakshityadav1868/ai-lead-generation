package parser

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// realisticStructured mirrors what domExtractJS produces on a rendered
// LinkedIn About page.
const realisticStructured = `{
	"name": "Acme Analytics",
	"tagline": "Analytics for builders",
	"description": "Acme Analytics builds product analytics for B2B SaaS teams across Europe and North America.",
	"website": "https://acme.io/?utm_source=linkedin",
	"industry": "Software Development",
	"company_size": "11-50 employees",
	"headquarters": "Berlin, Germany",
	"founded": "2019",
	"specialties": "Product Analytics, B2B SaaS, and Data Pipelines",
	"employees": "11-50",
	"followers": "18,450",
	"top_card_info": ["Software Development · Berlin, Germany · 18,450 followers"]
}`

func TestParseCompanyUsesStructuredDOMAsPrimary(t *testing.T) {
	// Shell HTML (as chromedp captures post-hydration: no Voyager blobs) plus
	// the collector's structured extraction.
	shell := `<html><head><title>(3) Acme Analytics: About | LinkedIn</title></head><body>` +
		strings.Repeat("<div>org-top-card layout</div>", 30) + `</body></html>`

	page := types.RawPage{
		URL:        "https://www.linkedin.com/company/acme-analytics",
		HTML:       shell,
		Structured: realisticStructured,
		Type:       string(types.PageKindCompany),
	}

	e, err := ParseCompany(page)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if e.Source != "dom" {
		t.Errorf("structured data must be the primary source, got %q", e.Source)
	}
	want := map[string]string{
		"name":         "Acme Analytics",
		"about":        "Acme Analytics builds product analytics for B2B SaaS teams across Europe and North America.",
		"website":      "https://acme.io",
		"domain":       "acme.io",
		"industry":     "Software Development",
		"employees":    "11-50",
		"headquarters": "Berlin, Germany",
		"founded":      "2019",
		"followers":    "18450",
	}
	got := map[string]string{
		"name":         e.Name,
		"about":        e.About,
		"website":      e.Website,
		"domain":       e.WebsiteDomain,
		"industry":     e.Industry,
		"employees":    e.Employees,
		"headquarters": e.Headquarters,
		"founded":      e.Founded,
		"followers":    e.Followers,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %q, want %q", k, got[k], w)
		}
	}
	if len(e.Specialties) != 3 {
		t.Errorf("specialties should split into 3, got %v", e.Specialties)
	}
	if e.ParserCertainty < 90 {
		t.Errorf("DOM extraction certainty should be >=90, got %d", e.ParserCertainty)
	}
}

func TestFromStructuredTopCardFillsGaps(t *testing.T) {
	// No About-grid fields; only the top card line - industry, location, and
	// followers must be mined from it.
	j := `{"name":"Beta Co","top_card_info":["IT Services · Pune, Maharashtra · 3,200 followers"],"employees":""}`
	e, ok := fromStructured(j, "https://www.linkedin.com/company/beta")
	if !ok {
		t.Fatal("expected structured parse to succeed")
	}
	if e.Industry != "IT Services" {
		t.Errorf("industry from top card = %q", e.Industry)
	}
	if e.Location != "Pune, Maharashtra" {
		t.Errorf("location from top card = %q", e.Location)
	}
	if e.Followers != "3200" {
		t.Errorf("followers from top card = %q", e.Followers)
	}
}

func TestEmployeesFromSize(t *testing.T) {
	cases := map[string]string{
		"11-50 employees":       "11-50",
		"10,001+ employees":     "10001+",
		"2-10 employees":        "2-10",
		"View all employees":    "",
		"":                      "",
		"501 - 1,000 employees": "501-1000",
	}
	for in, want := range cases {
		if got := employeesFromSize(in); got != want {
			t.Errorf("employeesFromSize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromStructuredRejectsNameless(t *testing.T) {
	if _, ok := fromStructured(`{"industry":"SaaS"}`, "u"); ok {
		t.Error("structured record without a name must be rejected")
	}
	if _, ok := fromStructured(`not json`, "u"); ok {
		t.Error("malformed structured JSON must be rejected")
	}
	if _, ok := fromStructured("", "u"); ok {
		t.Error("empty structured JSON must be rejected")
	}
}

// TestCleanTitleNameLegacyRecords covers the exact corrupted names observed in
// the production discovery state.
func TestCleanTitleNameLegacyRecords(t *testing.T) {
	cases := map[string]string{
		"(3) Sicapo: Posts | LinkedIn":                                     "Sicapo",
		"(3) Profit Cash Growth Podcast: Posts | ":                         "Profit Cash Growth Podcast",
		"(3) IPH Technologies - A Software &amp; Mobile: Posts | LinkedIn": "IPH Technologies - A Software & Mobile",
		"Acme":                      "Acme",
		"Acme: Overview | LinkedIn": "Acme",
	}
	for in, want := range cases {
		if got := CleanTitleName(in); got != want {
			t.Errorf("CleanTitleName(%q) = %q, want %q", in, got, want)
		}
	}
}
