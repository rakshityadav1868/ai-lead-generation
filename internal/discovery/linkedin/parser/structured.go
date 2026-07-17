package parser

import (
	"encoding/json"
	"regexp"
	"strings"
)

// domCompany mirrors the JSON the company collector's in-page extractor
// (domExtractJS) produces from the rendered About page. This is the primary
// metadata source for browser-collected pages: the hydrated DOM served by
// chromedp contains no Voyager <code> blobs, so DOM extraction is the only
// reliable way to read name/about/employees/industry from a live session.
type domCompany struct {
	Name         string   `json:"name"`
	Tagline      string   `json:"tagline"`
	Description  string   `json:"description"`
	Website      string   `json:"website"`
	Industry     string   `json:"industry"`
	CompanySize  string   `json:"company_size"`
	Headquarters string   `json:"headquarters"`
	Founded      string   `json:"founded"`
	Specialties  string   `json:"specialties"`
	CompanyType  string   `json:"company_type"`
	Employees    string   `json:"employees"`
	Followers    string   `json:"followers"`
	TopCardInfo  []string `json:"top_card_info"`
}

// employeesFromSize turns "11-50 employees" / "10,001+ employees" into the
// bare range ("11-50", "10001+"). Returns "" when no range is present.
var employeeRangePattern = regexp.MustCompile(`([\d,]+(?:\s*-\s*[\d,]+)?\+?)\s*employees`)

func employeesFromSize(s string) string {
	if m := employeeRangePattern.FindStringSubmatch(s); len(m) > 1 {
		return strings.ReplaceAll(strings.ReplaceAll(m[1], ",", ""), " ", "")
	}
	return ""
}

// fromStructured builds a CompanyEntity from the collector's DOM extraction.
// ok is false when the JSON is unusable or carries no name (caller falls back
// to Voyager / HTML extraction). Nothing is inferred: absent DOM fields stay
// empty.
func fromStructured(structuredJSON, url string) (*CompanyEntity, bool) {
	raw := strings.TrimSpace(structuredJSON)
	if raw == "" {
		return nil, false
	}
	var d domCompany
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, false
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		return nil, false
	}

	e := &CompanyEntity{
		Name:            name,
		LinkedInURL:     url,
		Website:         cleanWebsite(d.Website),
		Tagline:         strings.TrimSpace(d.Tagline),
		About:           strings.TrimSpace(d.Description),
		Description:     strings.TrimSpace(d.Description),
		Industry:        strings.TrimSpace(d.Industry),
		Headquarters:    strings.TrimSpace(d.Headquarters),
		Location:        strings.TrimSpace(d.Headquarters),
		Founded:         strings.TrimSpace(d.Founded),
		CompanyType:     strings.TrimSpace(d.CompanyType),
		Followers:       normalizeCount(d.Followers),
		Source:          "dom",
		ParserCertainty: 90,
	}

	// Employee range: prefer the explicit body match, else the size label.
	emp := strings.TrimSpace(d.Employees)
	if emp == "" {
		emp = employeesFromSize(d.CompanySize)
	}
	if emp != "" {
		e.Employees = emp
		e.EmployeeRange = emp
	}
	if cs := strings.TrimSpace(d.CompanySize); cs != "" {
		e.CompanySize = cs
	} else if emp != "" {
		e.CompanySize = emp + " employees"
	}

	// Specialties arrive as a comma-separated sentence on the About page.
	if sp := strings.TrimSpace(d.Specialties); sp != "" {
		sp = strings.TrimSuffix(sp, ".")
		parts := strings.FieldsFunc(sp, func(r rune) bool { return r == ',' || r == ';' })
		for _, p := range parts {
			p = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "and "))
			if p != "" {
				e.Specialties = append(e.Specialties, p)
			}
		}
	}

	// The top-card info line is "Industry · Location · N followers" - mine it
	// for anything the About grid didn't provide.
	fillFromTopCard(e, d.TopCardInfo)

	return e, true
}

// fillFromTopCard fills industry/location/followers gaps from the top-card
// info items. Items containing "follower"/"employee" counts are recognized by
// suffix; a two-part "City, Region" item is treated as location; a remaining
// plain item is treated as industry.
func fillFromTopCard(e *CompanyEntity, items []string) {
	for _, raw := range items {
		for _, part := range strings.Split(raw, "·") {
			it := strings.TrimSpace(part)
			if it == "" {
				continue
			}
			low := strings.ToLower(it)
			switch {
			case strings.Contains(low, "follower"):
				if e.Followers == "" {
					e.Followers = normalizeCount(strings.TrimSpace(strings.TrimSuffix(low, "followers")))
				}
			case strings.Contains(low, "employee"):
				if e.Employees == "" {
					if r := employeesFromSize(it); r != "" {
						e.Employees = r
						e.EmployeeRange = r
					}
				}
			case strings.Contains(it, ","):
				if e.Location == "" {
					e.Location = it
				}
				if e.Headquarters == "" {
					e.Headquarters = it
				}
			default:
				if e.Industry == "" && len(it) > 2 && !strings.ContainsAny(it, "0123456789") {
					e.Industry = it
				}
			}
		}
	}
}

// normalizeCount strips separators from a count string, preserving K/M
// suffixes as LinkedIn renders them ("25,304" → "25304", "1.2K" → "1.2K").
func normalizeCount(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
}

// fillGaps copies fields from src into dst wherever dst is empty. It never
// overwrites - the higher-priority source always wins. Used to layer
// DOM → Voyager → JSON-LD/OG extraction results.
func fillGaps(dst, src *CompanyEntity) {
	if dst == nil || src == nil {
		return
	}
	fill := func(d *string, s string) {
		if strings.TrimSpace(*d) == "" && strings.TrimSpace(s) != "" {
			*d = strings.TrimSpace(s)
		}
	}
	fill(&dst.Name, src.Name)
	fill(&dst.CanonicalName, src.CanonicalName)
	fill(&dst.Website, src.Website)
	fill(&dst.About, src.About)
	fill(&dst.Description, src.Description)
	fill(&dst.Tagline, src.Tagline)
	fill(&dst.Followers, src.Followers)
	fill(&dst.Industry, src.Industry)
	fill(&dst.Employees, src.Employees)
	fill(&dst.EmployeeRange, src.EmployeeRange)
	fill(&dst.CompanySize, src.CompanySize)
	fill(&dst.Headquarters, src.Headquarters)
	fill(&dst.Location, src.Location)
	fill(&dst.Founded, src.Founded)
	fill(&dst.CompanyType, src.CompanyType)
	fill(&dst.OrganizationURN, src.OrganizationURN)
	fill(&dst.OrganizationID, src.OrganizationID)
	fill(&dst.LogoURL, src.LogoURL)
	if len(dst.Specialties) == 0 && len(src.Specialties) > 0 {
		dst.Specialties = src.Specialties
	}
}
