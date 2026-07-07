package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

var (
	ValStatsMu         sync.Mutex
	ValStatsValid      int
	ValStatsCaptcha    int
	ValStatsLogin      int
	ValStatsCloudflare int
	ValStatsUnknown    int
)

func ResetValidationStats() {
	ValStatsMu.Lock()
	defer ValStatsMu.Unlock()
	ValStatsValid = 0
	ValStatsCaptcha = 0
	ValStatsLogin = 0
	ValStatsCloudflare = 0
	ValStatsUnknown = 0
}

func PrintValidationSummary() {
	ValStatsMu.Lock()
	defer ValStatsMu.Unlock()

	suspected := "NO"
	if ValStatsCaptcha > 0 || ValStatsCloudflare > 0 {
		suspected = "YES"
	}

	fmt.Printf("\nValidation Summary\n\nValid Pages:\n%d\n\nCaptcha:\n%d\n\nLogin:\n%d\n\nCloudflare:\n%d\n\nUnknown:\n%d\n\nFalse Positive Suspected:\n%s\n",
		ValStatsValid, ValStatsCaptcha, ValStatsLogin, ValStatsCloudflare, ValStatsUnknown, suspected)
}

type CompanyCollector struct {
	navigator    *navigator.Navigator
	mock         bool
	debugBrowser bool
	collectCount int
}

func NewCompanyCollector(nav *navigator.Navigator, debugBrowser bool) *CompanyCollector {
	mockEnv := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	return &CompanyCollector{
		navigator:    nav,
		mock:         mockEnv,
		debugBrowser: debugBrowser,
	}
}

// GenerateMockHTML builds realistic company profile HTML content for MOCK_LINKEDIN parity.
func GenerateMockHTML(e *parser.CompanyEntity) string {
	specialtiesStr := strings.Join(e.Specialties, ", ")
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<title>%s: About | LinkedIn</title>
<meta name="description" content="%s">
<meta property="og:title" content="%s | LinkedIn">
<meta property="og:description" content="%s">
<script type="application/ld+json">
{
  "@context": "http://schema.org",
  "@type": "Organization",
  "name": "%s",
  "url": "%s",
  "description": "%s",
  "logo": "%s"
}
</script>
</head>
<body>
<div class="org-top-card">
  <h1 class="org-top-card-summary__title">%s</h1>
  <div class="org-top-card-summary-info-list">
    <div>%s</div>
    <div>%s followers</div>
  </div>
</div>
<dl>
  <dt>Website</dt>
  <dd><a href="%s">%s</a></dd>
  <dt>Industry</dt>
  <dd>%s</dd>
  <dt>Company size</dt>
  <dd>%s</dd>
  <dt>Headquarters</dt>
  <dd>%s</dd>
  <dt>Founded</dt>
  <dd>%s</dd>
  <dt>Type</dt>
  <dd>%s</dd>
  <dt>Specialties</dt>
  <dd>%s</dd>
</dl>
</body>
</html>`, e.Name, e.Description, e.Name, e.Description, e.Name, e.Website, e.About, e.LogoURL, e.Name, e.Industry, e.Followers, e.Website, e.Website, e.Industry, e.Employees, e.Headquarters, e.Founded, e.CompanyType, specialtiesStr)
}

// companyRenderedExpr reports whether the org profile's top card has rendered.
const companyRenderedExpr = `(function(){var el=document.querySelector('.org-top-card-summary__title, main h1, [data-test-id="org-name"]');return el && el.innerText.trim().length>0;})()`

// domExtractJS extracts structured company metadata from the rendered About page.
const domExtractJS = `(function() {
	function txt(sel) { var el = document.querySelector(sel); return el ? el.innerText.trim() : ''; }
	var out = {};
	out.name = txt('.org-top-card-summary__title, main h1, [data-test-id="org-name"]');
	out.tagline = txt('.org-top-card-summary__tagline, .org-top-card__primary-content p');
	out.description = txt('.org-about-module__description, [class*="about-us__description"], section.artdeco-card p.break-words, p[class*="description"]');

	var infoItems = document.querySelectorAll('.org-top-card-summary-info-list__info-item, .org-top-card-summary-info-list div');
	var info = [];
	for (var i = 0; i < infoItems.length; i++) { var t = infoItems[i].innerText.trim(); if (t) info.push(t); }
	out.top_card_info = info.slice(0, 8);

	var body = (document.body && document.body.innerText) || '';
	var em = body.match(/([\d,]+(?:\s*-\s*[\d,]+)?\+?)\s+employees/);
	if (em) out.employees = em[1].replace(/\s|,/g, '');
	var fm = body.match(/([\d,.]+[KM]?)\s+followers/);
	if (fm) out.followers = fm[1].replace(/,/g, '');

	var dts = document.querySelectorAll('dt');
	for (var j = 0; j < dts.length; j++) {
		var label = dts[j].innerText.trim().toLowerCase();
		var dd = dts[j].nextElementSibling;
		while (dd && dd.tagName !== 'DD') dd = dd.nextElementSibling;
		if (!dd) continue;
		var val = dd.innerText.trim();
		if (!val) continue;
		if (label.indexOf('website') !== -1) {
			var a = dd.querySelector('a[href]');
			out.website = a ? a.href : val.split(/\s/)[0];
		}
		else if (label.indexOf('industry') !== -1) out.industry = val;
		else if (label.indexOf('company size') !== -1) out.company_size = val;
		else if (label.indexOf('headquarters') !== -1) out.headquarters = val;
		else if (label.indexOf('founded') !== -1) out.founded = val;
		else if (label.indexOf('specialties') !== -1) out.specialties = val;
		else if (label.indexOf('type') === 0 || label === 'company type') out.company_type = val;
	}
	return JSON.stringify(out);
})()`

func aboutURL(canonical string) string {
	u := strings.TrimRight(canonical, "/")
	if strings.HasSuffix(u, "/about") {
		return u + "/"
	}
	return u + "/about/"
}

func getCollectorTitle(html string) string {
	re := regexp.MustCompile(`(?i)<title.*?>(.*?)</title>`)
	m := re.FindStringSubmatch(html)
	if len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func (cc *CompanyCollector) Collect(ctx context.Context, targetURL, query string) (*types.RawPage, error) {
	if cc.mock {
		e := parser.GetMockCompanyEntity(targetURL)
		html := GenerateMockHTML(e)
		jsonBytes, _ := json.Marshal(e)
		return &types.RawPage{
			URL:         targetURL,
			HTML:        html,
			Structured:  string(jsonBytes),
			Type:        "company",
			FetchedAt:   time.Now(),
			SourceQuery: query,
		}, nil
	}

	if err := cc.navigator.Navigate(ctx, aboutURL(targetURL)); err != nil {
		return nil, fmt.Errorf("company collector: navigate: %w", err)
	}

	if _, err := guardPage(ctx, cc.navigator, targetURL, "company", companyRenderedExpr); err != nil {
		return nil, err
	}

	var structured string
	_ = cc.navigator.Browser().Evaluate(domExtractJS, &structured)

	html, err := cc.navigator.GetHTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("company collector: get HTML: %w", err)
	}

	// 1. Save raw HTML immediately
	_ = os.MkdirAll("debug", 0755)
	cc.collectCount++
	htmlFilename := fmt.Sprintf("debug/company-%d.html", cc.collectCount)
	_ = os.WriteFile(htmlFilename, []byte(html), 0644)

	fmt.Printf("\n[DEBUG] Raw HTML Saved: %s\nURL: %s\nHTML Length: %d\n", htmlFilename, targetURL, len(html))

	// Shared HTML validation check
	class := parser.ValidateLinkedInHTML(html)

	// Keep thread-safe statistics
	ValStatsMu.Lock()
	switch class {
	case parser.ValidCompanyPage:
		ValStatsValid++
	case parser.Captcha, parser.HumanVerify, parser.AccessDenied, parser.RateLimited:
		ValStatsCaptcha++
	case parser.LoginWall:
		ValStatsLogin++
	case parser.Cloudflare:
		ValStatsCloudflare++
	default:
		ValStatsUnknown++
	}
	ValStatsMu.Unlock()

	// 2. Save Validation Report
	lower := strings.ToLower(html)
	companyNameFound := strings.Contains(lower, "org-top-card-summary__title") || strings.Contains(lower, "org-name") || strings.Contains(lower, "companypageurl")
	aboutFound := strings.Contains(lower, "about") || strings.Contains(lower, "org-about-module")
	employeesFound := strings.Contains(lower, "employees") || strings.Contains(lower, "staffcountrange")
	industryFound := strings.Contains(lower, "industry")

	matchedKeywords := []string{}
	debugKeywords := []string{"captcha", "verify", "challenge", "security", "human", "cloudflare"}
	for _, kw := range debugKeywords {
		if strings.Contains(lower, kw) {
			matchedKeywords = append(matchedKeywords, kw)
		}
	}

	report := map[string]interface{}{
		"url":                targetURL,
		"title":              getCollectorTitle(html),
		"classification":     string(class),
		"matched_rule":       "Decision Tree: " + string(class),
		"matched_keywords":   matchedKeywords,
		"company_name_found": companyNameFound,
		"about_found":        aboutFound,
		"employees_found":    employeesFound,
		"industry_found":     industryFound,
	}
	jsonReportBytes, _ := json.MarshalIndent(report, "", "  ")
	_ = os.WriteFile(fmt.Sprintf("debug/company-%d.json", cc.collectCount), jsonReportBytes, 0644)

	if class != parser.ValidCompanyPage {
		navigator.ReportBlocked(targetURL, string(class), html)
		return nil, fmt.Errorf("company collector: invalid HTML page (%s) at %s", class, targetURL)
	}

	if cc.debugBrowser {
		_ = os.WriteFile(fmt.Sprintf("debug/company-collect-%d.html", cc.collectCount), []byte(html), 0644)
		_ = os.WriteFile(fmt.Sprintf("debug/company-collect-%d.structured.json", cc.collectCount), []byte(structured), 0644)

		var title string
		_ = cc.navigator.Browser().Evaluate("document.title", &title)
		fmt.Println("Browser Debug Mode (Company Collector)")
		fmt.Printf("  Current URL:       %s\n", targetURL)
		fmt.Printf("  Page Title:        %s\n", title)
		fmt.Printf("  HTML Size:         %.1f KB\n", float64(len(html))/1024.0)
		fmt.Printf("  Structured Size:   %d bytes\n", len(structured))
		fmt.Println()
	}

	return &types.RawPage{
		URL:         targetURL,
		HTML:        html,
		Structured:  structured,
		Type:        "company",
		FetchedAt:   time.Now(),
		SourceQuery: query,
	}, nil
}
