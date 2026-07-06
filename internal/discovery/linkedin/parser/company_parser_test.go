package parser

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// voyagerPage wraps an embedded Voyager JSON envelope in a realistic (large
// enough to pass the empty-document guard) HTML shell.
func voyagerPage(includedJSON string) string {
	padding := strings.Repeat("<div>company profile layout org-top-card</div>", 20)
	return `<!DOCTYPE html><html><head><title>Acme: Overview | LinkedIn</title></head><body>` +
		padding +
		`<code id="bpr-guid-1">` + includedJSON + `</code>` +
		`</body></html>`
}

const acmeVoyagerJSON = `{"included":[
  {"$type":"com.linkedin.voyager.dash.organization.Company",
   "name":"Acme Analytics","universalName":"acme-analytics","entityUrn":"urn:li:fsd_company:1234567",
   "tagline":"Analytics for builders","description":"Acme Analytics builds product analytics for B2B SaaS teams.",
   "websiteUrl":"https://acme.io/?utm_source=linkedin","staffCountRange":{"start":51,"end":200},
   "followingInfo":{"followerCount":18450},"foundedOn":{"year":2019},
   "headquarter":{"city":"San Francisco","geographicArea":"CA","country":"US"},
   "companyType":{"localizedName":"Privately Held"},
   "industryV2Taxonomy":[{"localizedName":"Software Development"}],
   "specialities":["Product Analytics","B2B SaaS","Data"],
   "logo":{"rootUrl":"https://media.licdn.com/logo.png"}}
]}`

func TestParseCompanyVoyagerExtractsAllFields(t *testing.T) {
	page := types.RawPage{URL: "https://www.linkedin.com/company/acme-analytics", HTML: voyagerPage(acmeVoyagerJSON), Type: string(types.PageKindCompany)}

	e, err := ParseCompany(page)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	checks := map[string]string{
		"name":         e.Name,
		"canonical":    e.CanonicalName,
		"website":      e.Website,
		"domain":       e.WebsiteDomain,
		"industry":     e.Industry,
		"employees":    e.Employees,
		"followers":    e.Followers,
		"founded":      e.Founded,
		"headquarters": e.Headquarters,
		"company_type": e.CompanyType,
		"tagline":      e.Tagline,
		"org_urn":      e.OrganizationURN,
		"org_id":       e.OrganizationID,
		"source":       e.Source,
	}
	want := map[string]string{
		"name":         "Acme Analytics",
		"canonical":    "acme-analytics",
		"website":      "https://acme.io", // UTM stripped
		"domain":       "acme.io",
		"industry":     "Software Development",
		"employees":    "51-200",
		"followers":    "18450",
		"founded":      "2019",
		"headquarters": "San Francisco, CA, US",
		"company_type": "Privately Held",
		"tagline":      "Analytics for builders",
		"org_urn":      "urn:li:fsd_company:1234567",
		"org_id":       "1234567",
		"source":       "voyager",
	}
	for k, w := range want {
		if checks[k] != w {
			t.Errorf("%s = %q, want %q", k, checks[k], w)
		}
	}
	if len(e.Specialties) != 3 {
		t.Errorf("expected 3 specialties, got %v", e.Specialties)
	}
	if e.LogoURL == "" {
		t.Error("expected logo URL extracted")
	}

	// A Voyager-parsed company should be near-complete.
	score, missing := Completeness(e)
	if score < 90 {
		t.Errorf("expected completeness >=90 for full Voyager record, got %d (missing %v)", score, missing)
	}
}

func TestParseCompanyRejectsBlockedPages(t *testing.T) {
	big := strings.Repeat("x", 500)
	cases := []struct {
		name string
		html string
		want ParseErrorCode
	}{
		{"login wall", `<html><body>` + big + `<div class="authwall">Join LinkedIn to see</div></body></html>`, ErrLoginWall},
		{"access denied", `<html><body>` + big + `Access to this page has been denied</body></html>`, ErrAccessDenied},
		{"cloudflare", `<html><body>` + big + `<div id="cf-browser-verification">checking</div></body></html>`, ErrCloudflare},
		{"rate limited 1015", `<html><body>` + big + `error code 1015</body></html>`, ErrRateLimited},
		{"captcha", `<html><body>` + big + `<div class="g-recaptcha"></div></body></html>`, ErrCaptcha},
		{"human verify", `<html><body>` + big + `Let's do a quick security check</body></html>`, ErrHumanVerify},
		{"empty document", `<html></html>`, ErrEmptyDocument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := types.RawPage{URL: "https://www.linkedin.com/company/acme", HTML: tc.html, Type: string(types.PageKindCompany)}
			_, err := ParseCompany(page)
			if !IsParseError(err) {
				t.Fatalf("expected *ParseError, got %v", err)
			}
			if Code(err) != tc.want {
				t.Errorf("code = %q, want %q", Code(err), tc.want)
			}
		})
	}
}

func TestParseCompanyRejectsNonCompanyKinds(t *testing.T) {
	page := types.RawPage{URL: "https://www.linkedin.com/in/some-person", HTML: "irrelevant", Type: string(types.PageKindPerson)}
	_, err := ParseCompany(page)
	if Code(err) != ErrNotCompanyLike {
		t.Fatalf("expected not_company_like, got %v", err)
	}
}

func TestParseCompanyRejectsPlaceholderName(t *testing.T) {
	// Valid-looking Voyager record but the name is the site placeholder.
	j := `{"included":[{"$type":"com.linkedin.voyager.organization.Company","name":"LinkedIn","entityUrn":"urn:li:company:1"}]}`
	page := types.RawPage{URL: "https://www.linkedin.com/company/x", HTML: voyagerPage(j), Type: string(types.PageKindCompany)}
	_, err := ParseCompany(page)
	if Code(err) != ErrPlaceholderName {
		t.Fatalf("expected placeholder_name, got %v", err)
	}
}

func TestParseCompanyMissingOrgIDRejected(t *testing.T) {
	// Voyager company record with no entityUrn → missing organization identifier.
	j := `{"included":[{"$type":"com.linkedin.voyager.organization.Company","name":"Acme Analytics"}]}`
	page := types.RawPage{URL: "https://www.linkedin.com/company/acme", HTML: voyagerPage(j), Type: string(types.PageKindCompany)}
	_, err := ParseCompany(page)
	if Code(err) != ErrMissingOrgID {
		t.Fatalf("expected missing_org_id, got %v", err)
	}
}

func TestParseCompanyHTMLFallback(t *testing.T) {
	// No Voyager JSON: fall back to title/meta extraction, lower certainty.
	big := strings.Repeat("<div>layout</div>", 30)
	htmlDoc := `<html><head><title>(3) Beta Corp: Overview | LinkedIn</title>` +
		`<meta name="description" content="Beta Corp does widgets."></head><body>` + big +
		`"websiteUrl":"https://betacorp.com"</body></html>`
	page := types.RawPage{URL: "https://www.linkedin.com/company/beta-corp", HTML: htmlDoc, Type: string(types.PageKindCompany)}

	e, err := ParseCompany(page)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if e.Name != "Beta Corp" {
		t.Errorf("name = %q, want Beta Corp (badge + tab suffix stripped)", e.Name)
	}
	if e.Source != "html" {
		t.Errorf("source = %q, want html", e.Source)
	}
	if e.Website != "https://betacorp.com" || e.WebsiteDomain != "betacorp.com" {
		t.Errorf("website=%q domain=%q", e.Website, e.WebsiteDomain)
	}
	if e.ParserCertainty >= 95 {
		t.Errorf("HTML fallback should have lower certainty than Voyager, got %d", e.ParserCertainty)
	}
}

func TestCompletenessScoring(t *testing.T) {
	full := &CompanyEntity{
		Name: "A", Description: "d", Industry: "i", Employees: "51-200", Website: "https://a.com",
		Headquarters: "SF", Followers: "100", Specialties: []string{"x"}, CompanyType: "Privately Held", Location: "SF",
	}
	if s, missing := Completeness(full); s != 100 || len(missing) != 0 {
		t.Errorf("full record: score=%d missing=%v, want 100/none", s, missing)
	}

	sparse := &CompanyEntity{Name: "A"}
	s, missing := Completeness(sparse)
	if s >= 30 {
		t.Errorf("name-only record should score low, got %d", s)
	}
	if len(missing) == 0 {
		t.Error("expected missing fields listed for sparse record")
	}
}
