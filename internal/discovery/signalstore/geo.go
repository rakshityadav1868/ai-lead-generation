package signalstore

import (
	"strings"
)

// LinkedIn geo URN numeric IDs for people-search queryParameters.geoUrn.
// Without these, Voyager personalizes to the cookie account's local area
// (e.g. Jaipur/India suggestions) instead of campaign ICP countries.
var linkedInGeoIDs = map[string]string{
	"united states": "103644278",
	"usa":           "103644278",
	"us":            "103644278",
	"u.s.":          "103644278",
	"u.s.a.":        "103644278",
	"america":       "103644278",
	"united kingdom": "101165590",
	"uk":            "101165590",
	"great britain": "101165590",
	"england":       "101165590",
	"scotland":      "101165590",
	"wales":         "101165590",
	"canada":        "101174742",
	"australia":     "101452733",
	"germany":       "101282230",
	"france":        "105015875",
	"netherlands":   "102890719",
	"ireland":       "104738515",
	"singapore":     "102454443",
	"india":         "102713980",
}

// GeoIDsForLocations maps campaign country/region labels to LinkedIn geo IDs.
// Deduped, stable order. Empty if nothing maps (caller should not search open-world).
func GeoIDsForLocations(locations []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, loc := range locations {
		id := geoIDForLabel(loc)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func geoIDForLabel(label string) string {
	low := strings.ToLower(strings.TrimSpace(label))
	if low == "" {
		return ""
	}
	if id, ok := linkedInGeoIDs[low]; ok {
		return id
	}
	// Partial: "United States of America", "US - Remote"
	for k, id := range linkedInGeoIDs {
		if strings.Contains(low, k) || strings.Contains(k, low) {
			return id
		}
	}
	return ""
}

// indiaLocationMarkers — hard-block when India is not in the campaign allowlist.
// LinkedIn secondarySubtitle often returns just a city ("Jaipur").
func indiaLocationMarkers() []string {
	return []string{
		"india", "bharat",
		"jaipur", "mumbai", "delhi", "new delhi", "ncr",
		"bangalore", "bengaluru", "hyderabad", "chennai", "madras",
		"pune", "gurgaon", "gurugram", "noida", "noida",
		"kolkata", "calcutta", "ahmedabad", "indore", "lucknow",
		"chandigarh", "kochi", "cochin", "trivandrum", "thiruvananthapuram",
		"coimbatore", "nagpur", "surat", "vadodara", "bhopal",
		"patna", "ranchi", "bhubaneswar", "visakhapatnam", "vijayawada",
		"mysore", "mysuru", "jaipur", "udaipur", "jodhpur", "agra",
		"rajasthan", "maharashtra", "karnataka", "tamil nadu", "telangana",
		"andhra pradesh", "gujarat", "kerala", "west bengal", "punjab",
		"haryana", "uttar pradesh", "madhya pradesh",
	}
}

// LocationICPFit gates people by geography against campaign countries.
//
// Rules:
//  1. If allowlist is empty → accept (no geo rule configured).
//  2. Always hard-block clear India markers when India is not allowlisted
//     (cookie accounts in India otherwise flood local suggestions).
//  3. If person location is present → must match an allowlisted country/region
//     or a well-known city in those countries; reject clear mismatches.
//  4. Empty location is OK only when no India markers appear in title/company
//     (search should already have geoUrn filters).
func LocationICPFit(personLocation, personTitle, personCompany string, allowed []string) (ok bool, reason string) {
	blob := strings.ToLower(strings.Join([]string{
		strings.TrimSpace(personLocation),
		strings.TrimSpace(personTitle),
		strings.TrimSpace(personCompany),
	}, " "))
	loc := strings.ToLower(strings.TrimSpace(personLocation))

	allowIndia := false
	var allowNorm []string
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		allowNorm = append(allowNorm, a)
		if a == "india" || strings.Contains(a, "india") {
			allowIndia = true
		}
	}

	// 2) Hard block local-India pollution when ICP is US/UK/CA/AU (etc.).
	// Use word-boundary matching so "India" does not hit "Indianapolis".
	if !allowIndia {
		if hit := firstIndiaMarker(loc); hit != "" {
			return false, "location outside ICP countries (India/local: " + hit + ")"
		}
		if hit := firstIndiaMarker(blob); hit != "" {
			return false, "location outside ICP countries (India/local: " + hit + ")"
		}
	}

	if len(allowNorm) == 0 {
		return true, "no geo allowlist"
	}

	// 3) Location present → must align with allowlist.
	if loc != "" {
		if locationMatchesAllowlist(loc, allowNorm) {
			return true, "location matches ICP countries"
		}
		// Clear foreign location with no allowlist hit.
		return false, "location not in ICP countries (" + strings.TrimSpace(personLocation) + ")"
	}

	// 4) Empty location — search geo filter should have scoped results; accept.
	return true, "location unknown — geo search filter only"
}

// firstIndiaMarker returns the first whole-token India geo marker in s, or "".
func firstIndiaMarker(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	for _, m := range indiaLocationMarkers() {
		if m == "" {
			continue
		}
		if containsWord(s, m) {
			return m
		}
	}
	return ""
}

// containsWord is true when needle appears as a whole word/phrase in hay
// (not as a substring of a longer word — "india" ∉ "indianapolis").
func containsWord(hay, needle string) bool {
	hay = strings.ToLower(hay)
	needle = strings.ToLower(strings.TrimSpace(needle))
	if needle == "" {
		return false
	}
	if hay == needle {
		return true
	}
	// Phrase with spaces: allow plain contains after padding.
	if strings.Contains(needle, " ") {
		return strings.Contains(" "+hay+" ", " "+needle+" ") || strings.Contains(hay, needle)
	}
	// Tokenize on non-letters.
	start := 0
	for i := 0; i <= len(hay); i++ {
		if i < len(hay) && isGeoWordChar(hay[i]) {
			continue
		}
		if i > start {
			tok := hay[start:i]
			if tok == needle {
				return true
			}
		}
		start = i + 1
	}
	return false
}

func isGeoWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

func locationMatchesAllowlist(loc string, allow []string) bool {
	for _, a := range allow {
		if a == "" {
			continue
		}
		if strings.Contains(loc, a) || strings.Contains(a, loc) {
			return true
		}
		// Country aliases / cities.
		for _, tok := range countryMatchTokens(a) {
			if tok != "" && strings.Contains(loc, tok) {
				return true
			}
		}
	}
	return false
}

func countryMatchTokens(country string) []string {
	c := strings.ToLower(strings.TrimSpace(country))
	switch {
	case c == "united states" || c == "usa" || c == "us" || c == "u.s." || c == "u.s.a." || c == "america":
		return []string{
			"united states", "usa", "u.s.", "america",
			"new york", "california", "texas", "florida", "illinois",
			"washington", "seattle", "san francisco", "los angeles", "boston",
			"chicago", "austin", "denver", "atlanta", "miami", "dallas",
			"san diego", "san jose", "bay area", "silicon valley",
			"remote, united states", "greater new york", "greater boston",
			"greater chicago", "greater seattle", "greater los angeles",
		}
	case c == "united kingdom" || c == "uk" || c == "great britain" || c == "england":
		return []string{
			"united kingdom", "uk", "england", "scotland", "wales",
			"london", "manchester", "birmingham", "edinburgh", "bristol",
			"cambridge", "oxford", "leeds", "glasgow",
		}
	case c == "canada":
		return []string{
			"canada", "toronto", "vancouver", "montreal", "ottawa",
			"calgary", "edmonton", "waterloo", "ontario", "british columbia",
		}
	case c == "australia":
		return []string{
			"australia", "sydney", "melbourne", "brisbane", "perth",
			"adelaide", "canberra", "nsw", "victoria",
		}
	case c == "germany":
		return []string{"germany", "berlin", "munich", "hamburg", "frankfurt", "cologne"}
	case c == "france":
		return []string{"france", "paris", "lyon", "marseille"}
	case c == "netherlands":
		return []string{"netherlands", "amsterdam", "rotterdam", "utrecht", "the hague"}
	case c == "ireland":
		return []string{"ireland", "dublin", "cork", "galway"}
	case c == "singapore":
		return []string{"singapore"}
	case c == "india":
		return indiaLocationMarkers()
	default:
		return []string{c}
	}
}
