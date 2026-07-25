package parser

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// CompanyEntity is the parsed LinkedIn company record. Every populated field is
// extracted from the page (Voyager JSON preferred, HTML fallback); nothing is
// inferred or fabricated. Absent fields are left empty (not "Unknown") so
// completeness scoring and website enrichment can reason about what is missing.
type CompanyEntity struct {
	Name          string   `json:"name"`
	CanonicalName string   `json:"canonical_name"` // universalName / slug
	LinkedInURL   string   `json:"linkedin_url"`
	Website       string   `json:"website"`
	WebsiteDomain string   `json:"website_domain"`
	About         string   `json:"about"`
	Description   string   `json:"description"`
	Tagline       string   `json:"tagline"`
	Followers     string   `json:"followers"`
	Industry      string   `json:"industry"`
	Employees     string   `json:"employees"`      // display string, e.g. "51-200"
	EmployeeRange string   `json:"employee_range"` // same as Employees, explicit
	CompanySize   string   `json:"company_size"`   // human label, e.g. "51-200 employees"
	Headquarters  string   `json:"headquarters"`
	Location      string   `json:"location"`
	Founded       string   `json:"founded"`
	CompanyType   string   `json:"company_type"`
	Specialties   []string `json:"specialties"`

	// Structured identity from LinkedIn's data model.
	OrganizationURN string `json:"organization_urn"`
	OrganizationID  string `json:"organization_id"`
	LogoURL         string `json:"logo_url"`

	// Provenance / parser certainty (feeds confidence derivation downstream).
	Source          string `json:"source"`           // "voyager" | "html" | "mock"
	ParserCertainty int    `json:"parser_certainty"` // 0-100

	FieldProvenance map[string]FieldProvenance `json:"field_provenance,omitempty"`
}

type FieldProvenance struct {
	EvidenceID   string `json:"evidence_id,omitempty"`
	SourceURL    string `json:"source_url,omitempty"`
	SourceDomain string `json:"source_domain,omitempty"`
	Extractor    string `json:"extractor,omitempty"`
	Confidence   int    `json:"confidence,omitempty"`
}

// ParseCompany parses a collected LinkedIn company page into a CompanyEntity.
// It rejects non-company kinds and interstitial/anti-bot pages with a typed
// *ParseError - such pages never become candidate companies.
func ParseCompany(page types.RawPage) (*CompanyEntity, error) {
	url := page.URL
	kind := classifier.ClassifyURL(url)
	if !classifier.IsCompanyLike(kind) {
		return nil, newParseError(ErrNotCompanyLike, url,
			fmt.Sprintf("kind %q; only company, showcase, and school pages are accepted", kind))
	}

	htmlVal := page.HTML

	// Mock pages short-circuit for legacy unit tests compatibility.
	if strings.Contains(htmlVal, "<!-- MOCK COMPANY PAGE") {
		e := GetMockCompanyEntity(url)
		e.Source = "mock"
		e.ParserCertainty = 100
		finalizeEntity(e, url)
		return e, nil
	}

	// Strict page validation: reject interstitial / blocked / anti-bot pages.
	class := ValidateLinkedInHTML(htmlVal)
	if class != ValidCompanyPage {
		var code ParseErrorCode
		switch class {
		case LoginWall:
			code = ErrLoginWall
		case Captcha:
			code = ErrCaptcha
		case Cloudflare:
			code = ErrCloudflare
		case RateLimited:
			code = ErrRateLimited
		case HumanVerify:
			code = ErrHumanVerify
		case AccessDenied:
			code = ErrAccessDenied
		case NotFound:
			code = ErrPlaceholderName
		default:
			code = ErrEmptyDocument
		}
		return nil, newParseError(code, url, fmt.Sprintf("page classification was %s", class))
	}

	// Initialize our target entity
	e := &CompanyEntity{
		LinkedInURL:     url,
		Source:          "unknown",
		FieldProvenance: make(map[string]FieldProvenance),
	}

	strategiesSucceeded := []string{}

	// Helper to merge fields from a source entity into target entity without overwriting
	mergeFields := func(src *CompanyEntity) {
		if src == nil {
			return
		}

		setField := func(field string, dest *string, srcVal string) {
			if *dest == "" && srcVal != "" {
				*dest = srcVal
				e.FieldProvenance[field] = FieldProvenance{
					SourceURL:    url,
					SourceDomain: cleanDomain(url),
					Extractor:    src.Source,
					Confidence:   src.ParserCertainty,
				}
			}
		}

		setField("name", &e.Name, src.Name)
		setField("canonical_name", &e.CanonicalName, src.CanonicalName)
		setField("website", &e.Website, src.Website)
		setField("about", &e.About, src.About)
		setField("description", &e.Description, src.Description)
		setField("tagline", &e.Tagline, src.Tagline)
		setField("followers", &e.Followers, src.Followers)
		setField("industry", &e.Industry, src.Industry)
		setField("employees", &e.Employees, src.Employees)
		setField("employee_range", &e.EmployeeRange, src.EmployeeRange)
		setField("company_size", &e.CompanySize, src.CompanySize)
		setField("headquarters", &e.Headquarters, src.Headquarters)
		setField("location", &e.Location, src.Location)
		setField("founded", &e.Founded, src.Founded)
		setField("company_type", &e.CompanyType, src.CompanyType)
		setField("logo_url", &e.LogoURL, src.LogoURL)

		if len(e.Specialties) == 0 && len(src.Specialties) > 0 {
			e.Specialties = src.Specialties
			e.FieldProvenance["specialties"] = FieldProvenance{
				SourceURL:    url,
				SourceDomain: cleanDomain(url),
				Extractor:    src.Source,
				Confidence:   src.ParserCertainty,
			}
		}
		if e.OrganizationURN == "" {
			e.OrganizationURN = src.OrganizationURN
		}
		if e.OrganizationID == "" {
			e.OrganizationID = src.OrganizationID
		}
		if e.Source == "unknown" || e.Source == "" {
			e.Source = src.Source
		}
		if e.ParserCertainty < src.ParserCertainty {
			e.ParserCertainty = src.ParserCertainty
		}
	}

	// 1. Rendered DOM (structured)
	if page.Structured != "" {
		if domEnt, ok := fromStructured(page.Structured, url); ok && domEnt.Name != "" {
			mergeFields(domEnt)
			strategiesSucceeded = append(strategiesSucceeded, "Rendered DOM")
		}
	}

	// Voyager JSON
	if vc, ok := extractVoyagerCompany(htmlVal); ok {
		if vc.OrganizationID == "" && vc.OrganizationURN == "" {
			return nil, newParseError(ErrMissingOrgID, url, "voyager record has no organization identifier")
		}
		voyagerEnt := fromVoyager(vc, url)
		if voyagerEnt.Name != "" {
			mergeFields(voyagerEnt)
			strategiesSucceeded = append(strategiesSucceeded, "Voyager JSON")
		}
	}

	// 2. JSON-LD
	if org, ok := extractSchemaOrgOrg(htmlVal); ok && org.Name != "" {
		jsonLDEnt := &CompanyEntity{
			Name:            strings.TrimSpace(org.Name),
			Website:         cleanWebsite(org.URL),
			LogoURL:         firstURLIn(org.Logo),
			Source:          "html",
			ParserCertainty: 65,
		}
		if strings.TrimSpace(org.Description) != "" {
			jsonLDEnt.Description = strings.TrimSpace(org.Description)
			jsonLDEnt.About = jsonLDEnt.Description
		}
		mergeFields(jsonLDEnt)
		strategiesSucceeded = append(strategiesSucceeded, "JSON-LD")
	}

	// 3. OpenGraph meta tags
	og := extractOpenGraph(htmlVal)
	if len(og) > 0 && og["title"] != "" {
		ogEnt := &CompanyEntity{
			Name:            cleanCompanyName(og["title"]),
			Description:     og["description"],
			About:           og["description"],
			LogoURL:         og["image"],
			Source:          "html",
			ParserCertainty: 60,
		}
		mergeFields(ogEnt)
		strategiesSucceeded = append(strategiesSucceeded, "OpenGraph meta")
	}

	// 4. Standard meta tags
	stdMetaEnt := &CompanyEntity{
		Source:          "html",
		ParserCertainty: 55,
	}
	description := extractRegex(htmlVal, `<meta name="description" content="([^"]+)"`)
	if description == "" {
		description = extractRegex(htmlVal, `<p class="[^"]*about[^"]*">([^<]+)</p>`)
	}
	description = html.UnescapeString(description)
	if description != "" {
		stdMetaEnt.Description = description
		stdMetaEnt.About = description
	}
	stdMetaEnt.Website = extractWebsite(htmlVal)
	stdMetaEnt.Industry = extractRegex(htmlVal, `industry":"([^"]+)"`)
	stdMetaEnt.OrganizationURN = extractRegex(htmlVal, `(urn:li:[a-z_]*company:\d+)`)
	stdMetaEnt.OrganizationID = orgIDFromURN(stdMetaEnt.OrganizationURN)
	if m := regexp.MustCompile(`staffCountRange":\{"start":(\d+),"end":(\d+)\}`).FindStringSubmatch(htmlVal); len(m) == 3 {
		start, _ := strconv.Atoi(m[1])
		end, _ := strconv.Atoi(m[2])
		if r := formatEmployeeRange(start, end); r != "" {
			stdMetaEnt.Employees = r
			stdMetaEnt.EmployeeRange = r
			stdMetaEnt.CompanySize = r + " employees"
		}
	}
	// Extract name from top card title class if available
	topCardName := extractRegex(htmlVal, `class="org-top-card-summary__title">([^<]+)`)
	if topCardName == "" {
		topCardName = extractRegex(htmlVal, `class="[^"]*top-card-summary__title[^"]*">([^<]+)`)
	}
	if topCardName != "" {
		stdMetaEnt.Name = cleanCompanyName(topCardName)
	}
	if stdMetaEnt.Description != "" || stdMetaEnt.Website != "" || stdMetaEnt.Industry != "" || stdMetaEnt.Name != "" {
		if stdMetaEnt.Name == "" {
			title := extractRegex(htmlVal, `<title>([^<]+)</title>`)
			stdMetaEnt.Name = cleanCompanyName(title)
		}
		mergeFields(stdMetaEnt)
		strategiesSucceeded = append(strategiesSucceeded, "Standard meta")
	}

	// 5. Title fallback
	if e.Name == "" {
		title := extractRegex(htmlVal, `<title>([^<]+)</title>`)
		name := cleanCompanyName(title)
		if name != "" {
			titleEnt := &CompanyEntity{
				Name:            name,
				Source:          "html",
				ParserCertainty: 50,
			}
			mergeFields(titleEnt)
			strategiesSucceeded = append(strategiesSucceeded, "Title fallback")
		}
	}

	finalizeEntity(e, url)

	if len(strategiesSucceeded) == 0 {
		return nil, newParseError(ErrEmptyDocument, url, "all extraction strategies failed to retrieve any data")
	}

	if errCode, bad := validateName(e.Name); bad {
		return nil, newParseError(errCode, url, fmt.Sprintf("parsed name is empty or placeholder after all fallbacks: %s", errCode))
	}

	fmt.Printf("Parser Strategies Succeeded for %s: %s\n", url, strings.Join(strategiesSucceeded, ", "))
	return e, nil
}

// fromVoyager maps a voyagerCompany into a CompanyEntity.
func fromVoyager(vc voyagerCompany, url string) *CompanyEntity {
	e := &CompanyEntity{
		Name:            vc.Name,
		CanonicalName:   vc.UniversalName,
		LinkedInURL:     url,
		Website:         vc.Website,
		About:           vc.Description,
		Description:     vc.Description,
		Tagline:         vc.Tagline,
		Followers:       strconv.Itoa(vc.FollowerCount),
		Industry:        vc.Industry,
		OrganizationURN: vc.OrganizationURN,
		OrganizationID:  vc.OrganizationID,
		LogoURL:         vc.LogoURL,
		Source:          "voyager",
		ParserCertainty: 90,
	}
	e.Website = cleanWebsite(e.Website)

	if r := formatEmployeeRange(vc.EmployeeStart, vc.EmployeeEnd); r != "" {
		e.Employees = r
		e.EmployeeRange = r
		e.CompanySize = r + " employees"
	}

	if vc.FoundedYear > 0 {
		e.Founded = strconv.Itoa(vc.FoundedYear)
	}
	e.Headquarters = vc.Headquarters
	e.CompanyType = vc.CompanyType
	e.Specialties = vc.Specialties

	return e
}

// fromHTML extracts a CompanyEntity from rendered HTML when no Voyager JSON is
// available. Lower parser certainty reflects the weaker source.
func fromHTML(htmlVal, url string) *CompanyEntity {
	title := extractRegex(htmlVal, `<title>([^<]+)</title>`)
	name := cleanCompanyName(title)

	description := extractRegex(htmlVal, `<meta name="description" content="([^"]+)"`)
	if description == "" {
		description = extractRegex(htmlVal, `<p class="[^"]*about[^"]*">([^<]+)</p>`)
	}
	description = html.UnescapeString(description)

	e := &CompanyEntity{
		Name:            name,
		LinkedInURL:     url,
		Website:         extractWebsite(htmlVal),
		About:           description,
		Description:     description,
		Industry:        extractRegex(htmlVal, `industry":"([^"]+)"`),
		OrganizationURN: extractRegex(htmlVal, `(urn:li:[a-z_]*company:\d+)`),
		Source:          "html",
		ParserCertainty: 55,
	}
	e.OrganizationID = orgIDFromURN(e.OrganizationURN)
	if m := regexp.MustCompile(`staffCountRange":\{"start":(\d+),"end":(\d+)\}`).FindStringSubmatch(htmlVal); len(m) == 3 {
		start, _ := strconv.Atoi(m[1])
		end, _ := strconv.Atoi(m[2])
		if r := formatEmployeeRange(start, end); r != "" {
			e.Employees = r
			e.EmployeeRange = r
			e.CompanySize = r + " employees"
		}
	}

	if enrichFromFallbacks(e, htmlVal) {
		e.ParserCertainty = 65
	}
	return e
}

// finalizeEntity fills derived fields that do not depend on the source: the
// website domain (from the resolved website) and the LinkedIn URL.
func finalizeEntity(e *CompanyEntity, url string) {
	e.LinkedInURL = url
	if e.Website != "" {
		e.WebsiteDomain = cleanDomain(e.Website)
	}
}

func formatEmployeeRange(start, end int) string {
	if start <= 0 && end <= 0 {
		return ""
	}
	if end <= 0 {
		return fmt.Sprintf("%d+", start)
	}
	return fmt.Sprintf("%d-%d", start, end)
}

func extractWebsite(rawHTML string) string {
	w := extractRegex(rawHTML, `websiteUrl":"([^"]+)"`)
	if w == "" {
		w = extractRegex(rawHTML, `href="([^"]+)"[^>]*>[^<]*Website[^<]*</a>`)
	}
	if w == "" {
		w = extractRegex(rawHTML, `(?si)website</dt>\s*<dd>\s*<a\s+href="([^"]+)"`)
	}
	return cleanWebsite(w)
}

func cleanWebsite(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if idx := strings.Index(raw, "?"); idx != -1 {
		raw = raw[:idx]
	}
	raw = strings.TrimRight(raw, "/")
	return raw
}

func CleanTitleName(name string) string {
	return cleanCompanyName(name)
}

func cleanCompanyName(title string) string {
	t := html.UnescapeString(title)
	// Strip badges, e.g. "(5) Acme | LinkedIn" -> "Acme"
	if strings.HasPrefix(t, "(") {
		if end := strings.Index(t, ")"); end != -1 {
			t = t[end+1:]
		}
	}
	t = strings.TrimSpace(t)

	// Strip LinkedIn suffixes.
	suffixes := []string{
		": Overview | LinkedIn",
		": About | LinkedIn",
		": Posts | LinkedIn",
		": Overview |",
		": About |",
		": Posts |",
		": Overview",
		": About",
		": Posts",
		" | LinkedIn",
		" | linkedin",
		" |",
	}
	for _, s := range suffixes {
		if strings.HasSuffix(strings.ToLower(t), strings.ToLower(s)) {
			t = t[:len(t)-len(s)]
			break
		}
	}
	return strings.TrimSpace(t)
}

func extractRegex(htmlVal, pattern string) string {
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(htmlVal)
	if len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func GetMockCompanyEntity(url string) *CompanyEntity {
	if strings.Contains(url, "clerk") {
		return &CompanyEntity{
			Name:         "Clerk",
			LinkedInURL:  "https://www.linkedin.com/company/clerk",
			Website:      "https://clerk.com",
			About:        "Developer-First Authentication and User Management Platform",
			Description:  "Clerk is a developer-first authentication platform built for Next.js, React, and modern web frameworks.",
			Followers:    "25000",
			Industry:     "Developer Tools",
			Employees:    "51-200",
			Headquarters: "San Francisco, CA",
			Founded:      "2020",
			CompanyType:  "Privately Held",
			Specialties:  []string{"Authentication", "User Management", "Next.js", "React", "Security"},
		}
	}
	if strings.Contains(url, "framer") {
		return &CompanyEntity{
			Name:         "Framer",
			LinkedInURL:  "https://www.linkedin.com/company/framer",
			Website:      "https://framer.com",
			About:        "Interactive Design & Website Generation Platform",
			Description:  "Framer is the design tool that does it all. Design your layout and generate React code.",
			Followers:    "30000",
			Industry:     "Design Software",
			Employees:    "11-50",
			Headquarters: "Amsterdam, Netherlands",
			Founded:      "2014",
			CompanyType:  "Privately Held",
			Specialties:  []string{"Design Tools", "Web Development", "Prototyping", "React"},
		}
	}
	if strings.Contains(url, "changedetection") {
		return &CompanyEntity{
			Name:         "ChangeDetection.io",
			LinkedInURL:  "https://www.linkedin.com/company/changedetection-io",
			Website:      "https://changedetection.io",
			About:        "Open source webpage change monitoring",
			Description:  "ChangeDetection.io is the leading webpage change detection and notification platform.",
			Followers:    "1500",
			Industry:     "Software Development",
			Employees:    "1-10",
			Headquarters: "Berlin, Germany",
			Founded:      "2021",
			CompanyType:  "Self-Employed",
			Specialties:  []string{"Web Monitoring", "Alerting", "Page Diffing", "Open Source"},
		}
	}
	if strings.Contains(url, "brandzaha") {
		return &CompanyEntity{
			Name:         "Brandzaha Creative Agency",
			LinkedInURL:  "https://www.linkedin.com/company/brandzaha-creative-agency",
			Website:      "https://brandzaha.com",
			About:        "Full-service design and marketing agency",
			Description:  "Brandzaha is a boutique marketing and design agency offering tailored creative solutions.",
			Followers:    "800",
			Industry:     "Marketing & Advertising",
			Employees:    "1-10",
			Headquarters: "New York, NY",
			Founded:      "2022",
			CompanyType:  "Privately Held",
			Specialties:  []string{"Branding", "Creative Assets", "Outsourcing"},
		}
	}

	return &CompanyEntity{
		Name:         "Generic Company",
		LinkedInURL:  url,
		Website:      "",
		About:        "Mock placeholder description.",
		Description:  "Mock placeholder description.",
		Followers:    "Unknown",
		Industry:     "Unknown",
		Employees:    "Unknown",
		Headquarters: "Unknown",
		Founded:      "Unknown",
		CompanyType:  "Unknown",
		Specialties:  nil,
	}
}

// url package helper for finalizeEntity to avoid cycles with engine
func cleanDomain(website string) string {
	if website == "" {
		return ""
	}
	d := strings.ToLower(strings.TrimSpace(website))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.IndexAny(d, "/?#"); idx >= 0 {
		d = d[:idx]
	}
	return d
}
