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

func TestParserRegressions(t *testing.T) {
	// 1. Valid company About page
	aboutHTML := `<!DOCTYPE html><html><head><title>OpenAI: About | LinkedIn</title></head><body>
	<h1 class="org-top-card-summary__title">OpenAI</h1>
	<dt>Website</dt><dd><a href="https://openai.com">openai.com</a></dd>
	</body></html>`
	p1, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/openai", HTML: aboutHTML})
	if err != nil {
		t.Errorf("About page failed: %v", err)
	} else if p1.Name != "OpenAI" || p1.Website != "https://openai.com" {
		t.Errorf("About page parsed incorrectly: %+v", p1)
	}

	// 2. Valid Overview page
	overviewHTML := `<!DOCTYPE html><html><head><title>(5) Google | LinkedIn</title></head><body>
	<code id="bpr-guid-1">{"included":[{"$type":"com.linkedin.voyager.dash.organization.Company","name":"Google","universalName":"google","entityUrn":"urn:li:fsd_company:123"}]}</code>
	</body></html>`
	p2, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/google", HTML: overviewHTML})
	if err != nil {
		t.Errorf("Overview page failed: %v", err)
	} else if p2.Name != "Google" || p2.CanonicalName != "google" {
		t.Errorf("Overview page parsed incorrectly: %+v", p2)
	}

	// 3. Login wall
	loginHTML := `<!DOCTYPE html><html><head><title>Sign Up | LinkedIn</title></head><body>
	<div>Please log in or sign up to continue</div>
	</body></html>`
	_, err = ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/google", HTML: loginHTML})
	if err == nil || Code(err) != ErrLoginWall {
		t.Errorf("Expected login_wall error, got %v", err)
	}

	// 4. Captcha (Human Verification)
	captchaHTML := `<!DOCTYPE html><html><head><title>Security Check | LinkedIn</title></head><body>
	<div>Please verify you are a human</div>
	</body></html>`
	_, err = ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/google", HTML: captchaHTML})
	if err == nil || Code(err) != ErrHumanVerify {
		t.Errorf("Expected human_verification error, got %v", err)
	}

	// 5. Cloudflare (Rate Limited 1015)
	cfHTML := `<!DOCTYPE html><html><head><title>Attention Required! | Cloudflare</title></head><body>
	<div>error code 1015: you are being rate limited</div>
	</body></html>`
	_, err = ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/google", HTML: cfHTML})
	if err == nil || (Code(err) != ErrRateLimited && Code(err) != ErrCloudflare) {
		t.Errorf("Expected rate_limited or cloudflare error, got %v", err)
	}

	// 6. Missing metadata
	emptyHTML := `<!DOCTYPE html><html><head><title>LinkedIn</title></head><body>
	<div>Just regular generic content without titles or headers or schemas</div>
	</body></html>`
	_, err = ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/google", HTML: emptyHTML})
	if err == nil {
		t.Errorf("Expected parse failure on missing metadata, got success")
	}

	// 7. Company with only JSON-LD
	jsonldHTML := `<!DOCTYPE html><html><head><title>Beta Co | LinkedIn</title>
	<script type="application/ld+json">
	{
	  "@context": "http://schema.org",
	  "@type": "Organization",
	  "name": "Beta Co",
	  "url": "https://betaco.com",
	  "description": "JSON-LD beta description"
	}
	</script>
	</head><body></body></html>`
	p7, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/beta", HTML: jsonldHTML})
	if err != nil {
		t.Errorf("JSON-LD only failed: %v", err)
	} else if p7.Name != "Beta Co" || p7.Website != "https://betaco.com" || p7.Description != "JSON-LD beta description" {
		t.Errorf("JSON-LD only parsed incorrectly: %+v", p7)
	}

	// 8. Company with only meta tags
	metaHTML := `<!DOCTYPE html><html><head><title>Meta Co | LinkedIn</title>
	<meta name="description" content="Meta description details">
	<meta property="og:title" content="Meta Co | LinkedIn">
	<meta property="og:description" content="OG description details">
	</head><body></body></html>`
	p8, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/meta", HTML: metaHTML})
	if err != nil {
		t.Errorf("Meta tags only failed: %v", err)
	} else if p8.Name != "Meta Co" || p8.Description != "OG description details" {
		t.Errorf("Meta tags only parsed incorrectly: %+v", p8)
	}

	// 9. Valid Company Page containing recaptcha script, CSP headers, and "challenge" in description
	valChallengeHTML := `<!DOCTYPE html><html><head><title>Acme Security | LinkedIn</title>
	<meta name="Content-Security-Policy" content="script-src 'self' https://www.google.com/recaptcha/;">
	<script src="https://www.google.com/recaptcha/api.js"></script>
	<script type="application/ld+json">
	{
	  "@context": "http://schema.org",
	  "@type": "Organization",
	  "name": "Acme Security",
	  "url": "https://acmesecurity.com",
	  "description": "We help businesses overcome complex engineering and security challenge operations."
	}
	</script>
	</head><body>
	<div class="org-top-card-summary__title">Acme Security</div>
	<div class="about-us__description">We solve security challenges.</div>
	</body></html>`
	p9, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/acmesecurity", HTML: valChallengeHTML})
	if err != nil {
		t.Errorf("Valid company with recaptcha/CSP/challenge failed: %v", err)
	} else if p9.Name != "Acme Security" {
		t.Errorf("Name parsed incorrectly: %q", p9.Name)
	}

	// 10. Company description containing "help businesses overcome security challenges"
	overcomeHTML := `<!DOCTYPE html><html><head><title>SecureCorp | LinkedIn</title>
	<script type="application/ld+json">
	{
	  "@context": "http://schema.org",
	  "@type": "Organization",
	  "name": "SecureCorp",
	  "url": "https://securecorp.com",
	  "description": "We help businesses overcome security challenges globally."
	}
	</script>
	</head><body>
	<div class="org-top-card-summary__title">SecureCorp</div>
	<div class="about-us__description">help businesses overcome security challenges</div>
	</body></html>`
	p10, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/securecorp", HTML: overcomeHTML})
	if err != nil {
		t.Errorf("Company with 'overcome security challenges' failed: %v", err)
	} else if p10.Name != "SecureCorp" {
		t.Errorf("Name parsed incorrectly: %q", p10.Name)
	}

	// 11. Normal company About page
	normalHTML := `<!DOCTYPE html><html><head><title>Acme Corp | LinkedIn</title>
	<script type="application/ld+json">
	{
	  "@context": "http://schema.org",
	  "@type": "Organization",
	  "name": "Acme Corp",
	  "url": "https://acme.com",
	  "description": "Acme Corp description details."
	}
	</script>
	</head><body>
	<div class="org-top-card-summary__title">Acme Corp</div>
	</body></html>`
	p11, err := ParseCompany(types.RawPage{URL: "https://www.linkedin.com/company/acme", HTML: normalHTML})
	if err != nil {
		t.Errorf("Normal company About page failed: %v", err)
	} else if p11.Name != "Acme Corp" {
		t.Errorf("Name parsed incorrectly: %q", p11.Name)
	}
}
