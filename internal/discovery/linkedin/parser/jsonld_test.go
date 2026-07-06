package parser

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// A non-Voyager page that carries schema.org JSON-LD must still yield rich
// fields via the fallback path.
func TestParseCompanyJSONLDFallback(t *testing.T) {
	big := strings.Repeat("<div>layout org-top-card</div>", 20)
	htmlDoc := `<html><head><title>Gamma: Overview | LinkedIn</title>` +
		`<script type="application/ld+json">{"@context":"https://schema.org","@type":"Organization",` +
		`"name":"Gamma Systems","description":"Gamma builds observability tools.",` +
		`"url":"https://gamma.dev","logo":"https://gamma.dev/logo.png"}</script>` +
		`</head><body>` + big + `</body></html>`

	page := types.RawPage{URL: "https://www.linkedin.com/company/gamma", HTML: htmlDoc, Type: string(types.PageKindCompany)}
	e, err := ParseCompany(page)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if e.Name != "Gamma" && e.Name != "Gamma Systems" {
		t.Errorf("name = %q", e.Name)
	}
	if e.Description == "" {
		t.Error("JSON-LD description should fill the empty description")
	}
	if e.Website != "https://gamma.dev" || e.WebsiteDomain != "gamma.dev" {
		t.Errorf("JSON-LD website not extracted: %q / %q", e.Website, e.WebsiteDomain)
	}
	if e.LogoURL == "" {
		t.Error("JSON-LD logo should be extracted")
	}
	if e.ParserCertainty <= 55 {
		t.Errorf("structured fallback should raise certainty above title-only, got %d", e.ParserCertainty)
	}
}

func TestParseCompanyOpenGraphFallback(t *testing.T) {
	big := strings.Repeat("<div>layout org-top-card</div>", 20)
	htmlDoc := `<html><head><title>| LinkedIn</title>` +
		`<meta property="og:title" content="Delta Labs"/>` +
		`<meta property="og:description" content="Delta Labs does robotics."/>` +
		`</head><body>` + big + `</body></html>`

	page := types.RawPage{URL: "https://www.linkedin.com/company/delta-labs", HTML: htmlDoc, Type: string(types.PageKindCompany)}
	e, err := ParseCompany(page)
	if err != nil {
		t.Fatalf("expected success (og fallback), got %v", err)
	}
	if e.Name != "Delta Labs" {
		t.Errorf("og:title should provide name, got %q", e.Name)
	}
	if !strings.Contains(e.Description, "robotics") {
		t.Errorf("og:description should fill description, got %q", e.Description)
	}
}

func TestExtractOpenGraphBothAttributeOrders(t *testing.T) {
	og := extractOpenGraph(`<meta content="Acme" property="og:title"><meta property="og:image" content="https://x/y.png">`)
	if og["title"] != "Acme" {
		t.Errorf("reversed-attribute og:title not parsed: %v", og)
	}
	if og["image"] != "https://x/y.png" {
		t.Errorf("og:image not parsed: %v", og)
	}
}
