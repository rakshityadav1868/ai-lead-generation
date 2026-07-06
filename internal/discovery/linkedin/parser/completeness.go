package parser

import "strings"

// completenessField is one weighted field in the metadata completeness score.
type completenessField struct {
	name    string
	weight  int
	present func(*CompanyEntity) bool
}

func nonEmpty(s string) bool { return strings.TrimSpace(s) != "" }

// completenessFields is the weighted field set from the spec. Name and website
// carry the most weight (they anchor identity and enrichment); the rest are
// evenly weighted. Weights sum to 100 so the score is a direct percentage.
var completenessFields = []completenessField{
	{"name", 15, func(e *CompanyEntity) bool { return nonEmpty(e.Name) }},
	{"description", 12, func(e *CompanyEntity) bool { return nonEmpty(e.Description) || nonEmpty(e.About) }},
	{"industry", 12, func(e *CompanyEntity) bool { return nonEmpty(e.Industry) }},
	{"employees", 11, func(e *CompanyEntity) bool { return nonEmpty(e.Employees) || nonEmpty(e.EmployeeRange) }},
	{"website", 15, func(e *CompanyEntity) bool { return nonEmpty(e.Website) }},
	{"headquarters", 8, func(e *CompanyEntity) bool { return nonEmpty(e.Headquarters) || nonEmpty(e.Location) }},
	{"followers", 7, func(e *CompanyEntity) bool { return nonEmpty(e.Followers) }},
	{"specialities", 8, func(e *CompanyEntity) bool { return len(e.Specialties) > 0 }},
	{"company_type", 6, func(e *CompanyEntity) bool { return nonEmpty(e.CompanyType) }},
	{"location", 6, func(e *CompanyEntity) bool { return nonEmpty(e.Location) || nonEmpty(e.Headquarters) }},
}

// Completeness returns the weighted metadata completeness percentage (0-100)
// and the list of missing field names (in declaration order). It is pure and
// deterministic.
func Completeness(e *CompanyEntity) (score int, missing []string) {
	if e == nil {
		return 0, nil
	}
	total := 0
	got := 0
	for _, f := range completenessFields {
		total += f.weight
		if f.present(e) {
			got += f.weight
		} else {
			missing = append(missing, f.name)
		}
	}
	if total == 0 {
		return 0, missing
	}
	return int(float64(got)/float64(total)*100 + 0.5), missing
}
