package unipileengine

import (
	"regexp"
	"strings"
)

// Location enforcement for lead discovery, ported from Omentir's geo.ts.
//
// LinkedIn returns whatever the searching account's network surfaces, ignoring
// the target country entirely — so a search for "Head of Sales" over-weights
// the account owner's home market even when the agent targets another region.
// We enforce the target country ourselves by matching each discovered lead's
// profile location against the target locations and dropping the ones that
// clearly don't belong.
//
// Matching is deliberately country-level and alias-aware: LinkedIn locations
// rarely name the country ("San Francisco Bay Area", "Greater London",
// "Bengaluru"), so each supported target country carries its demonyms,
// abbreviations, states/provinces, and major metros. A blank/unknown location
// is KEPT (many search results omit it until enriched) — only a location that
// is present AND matches no target is dropped.

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// canonical folds accents, lowercases, and collapses every non-alphanumeric run
// to a single space so "Montréal, Québec" and "montreal quebec" compare equal.
func canonical(value string) string {
	value = foldAccents(value)
	value = strings.ToLower(value)
	value = nonAlnum.ReplaceAllString(value, " ")
	return strings.TrimSpace(value)
}

// foldAccents strips common Latin-1/diacritic accents to their ASCII base so
// location matching is accent-insensitive without pulling in x/text.
func foldAccents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if repl, ok := accentFold[r]; ok {
			b.WriteString(repl)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

var accentFold = map[rune]string{
	'á': "a", 'à': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a", 'Á': "A", 'À': "A", 'Â': "A", 'Ä': "A", 'Ã': "A", 'Å': "A",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'É': "E", 'È': "E", 'Ê': "E", 'Ë': "E",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'Í': "I", 'Ì': "I", 'Î': "I", 'Ï': "I",
	'ó': "o", 'ò': "o", 'ô': "o", 'ö': "o", 'õ': "o", 'ø': "o", 'Ó': "O", 'Ò': "O", 'Ô': "O", 'Ö': "O", 'Õ': "O", 'Ø': "O",
	'ú': "u", 'ù': "u", 'û': "u", 'ü': "u", 'Ú': "U", 'Ù': "U", 'Û': "U", 'Ü': "U",
	'ñ': "n", 'Ñ': "N", 'ç': "c", 'Ç': "C", 'ß': "ss",
}

// containsPhrase does a whole-phrase match so short aliases like "us"/"uk"
// can't match inside "Houston"/"Ukraine". Padding with spaces turns "contains
// word" into a plain substring test on canonical, space-delimited strings.
func containsPhrase(haystack, phrase string) bool {
	needle := canonical(phrase)
	if needle == "" {
		return false
	}
	return strings.Contains(" "+haystack+" ", " "+needle+" ")
}

// countryAliases maps a country -> aliases (name, demonyms, abbreviations,
// states/provinces, metros). Focused on the English-speaking B2B markets that
// are the realistic targets; countries not listed still match on their own name
// via the fallback in aliasesForTarget. Ambiguous single tokens (e.g.
// "Victoria", "Georgia") are intentionally left out — a false keep is cheaper
// than dropping a legitimate lead.
var countryAliases = map[string][]string{
	"united states": {
		"united states", "united states of america", "usa", "u s a", "us", "u s",
		"america", "silicon valley",
		"alabama", "alaska", "arizona", "arkansas", "california", "colorado",
		"connecticut", "delaware", "florida", "hawaii", "idaho", "illinois",
		"indiana", "iowa", "kansas", "kentucky", "louisiana", "maine", "maryland",
		"massachusetts", "michigan", "minnesota", "mississippi", "missouri",
		"montana", "nebraska", "nevada", "new hampshire", "new jersey",
		"new mexico", "new york", "north carolina", "north dakota", "ohio",
		"oklahoma", "oregon", "pennsylvania", "rhode island", "south carolina",
		"south dakota", "tennessee", "texas", "utah", "vermont", "virginia",
		"washington", "west virginia", "wisconsin", "wyoming",
		"new york city", "san francisco", "san francisco bay area", "bay area",
		"los angeles", "greater los angeles", "seattle", "greater seattle area",
		"austin", "boston", "greater boston", "chicago", "denver", "miami",
		"atlanta", "dallas", "dallas fort worth", "houston", "philadelphia",
		"washington dc", "washington dc baltimore area", "phoenix", "san diego",
		"portland", "minneapolis", "detroit", "pittsburgh", "nashville",
		"charlotte", "salt lake city", "raleigh", "tampa", "orlando",
	},
	"canada": {
		"canada", "canadian",
		"ontario", "quebec", "british columbia", "alberta", "manitoba",
		"saskatchewan", "nova scotia", "new brunswick", "newfoundland",
		"prince edward island",
		"toronto", "greater toronto area", "vancouver", "montreal", "calgary",
		"ottawa", "edmonton", "winnipeg", "mississauga",
	},
	"united kingdom": {
		"united kingdom", "uk", "u k", "britain", "great britain", "british",
		"england", "scotland", "wales", "northern ireland",
		"london", "greater london", "manchester", "birmingham", "edinburgh",
		"bristol", "leeds", "glasgow", "liverpool", "cambridge", "oxford",
		"sheffield", "nottingham", "cardiff", "belfast",
	},
	"ireland":   {"ireland", "irish", "dublin", "cork", "galway"},
	"australia": {"australia", "australian", "new south wales", "queensland", "western australia", "south australia", "tasmania", "australian capital territory", "sydney", "melbourne", "brisbane", "perth", "adelaide", "canberra", "gold coast", "nsw", "vic", "qld", "sa", "wa", "act", "tas"},
	"new zealand":          {"new zealand", "auckland", "wellington", "christchurch"},
	"singapore":            {"singapore"},
	"united arab emirates": {"united arab emirates", "uae", "u a e", "dubai", "abu dhabi", "sharjah"},
	"india":                {"india", "indian", "bangalore", "bengaluru", "mumbai", "delhi", "new delhi", "gurgaon", "gurugram", "hyderabad", "chennai", "pune", "kolkata", "ahmedabad", "noida", "maharashtra", "karnataka", "tamil nadu", "telangana", "gujarat"},
	"germany":              {"germany", "german", "deutschland", "berlin", "munich", "munchen", "hamburg", "frankfurt", "cologne", "koln", "stuttgart"},
	"france":               {"france", "french", "paris", "lyon", "marseille", "toulouse", "ile de france"},
	"netherlands":          {"netherlands", "dutch", "holland", "amsterdam", "rotterdam", "the hague", "utrecht", "eindhoven"},
	"spain":                {"spain", "spanish", "espana", "madrid", "barcelona", "valencia", "seville"},
	"italy":                {"italy", "italian", "italia", "rome", "milan", "milano", "turin", "naples"},
	"switzerland":          {"switzerland", "swiss", "zurich", "geneva", "basel", "bern", "lausanne"},
	"sweden":               {"sweden", "swedish", "stockholm", "gothenburg", "malmo"},
	"norway":               {"norway", "norwegian", "oslo", "bergen"},
	"denmark":              {"denmark", "danish", "copenhagen", "aarhus"},
	"finland":              {"finland", "finnish", "helsinki", "espoo"},
	"poland":               {"poland", "polish", "warsaw", "krakow", "wroclaw", "gdansk"},
	"portugal":             {"portugal", "portuguese", "lisbon", "porto"},
	"belgium":              {"belgium", "belgian", "brussels", "antwerp", "ghent"},
	"austria":              {"austria", "austrian", "vienna", "salzburg", "graz"},
	"israel":               {"israel", "israeli", "tel aviv", "jerusalem", "haifa"},
	"japan":                {"japan", "japanese", "tokyo", "osaka", "yokohama", "kyoto"},
	"south korea":          {"south korea", "korea", "korean", "seoul", "busan"},
	"brazil":               {"brazil", "brazilian", "brasil", "sao paulo", "rio de janeiro"},
	"mexico":               {"mexico", "mexican", "mexico city", "guadalajara", "monterrey"},
	"south africa":         {"south africa", "south african", "johannesburg", "cape town", "durban"},
}

// regionCountries expands the multi-country regions users pick into their
// member countries so "North America" keeps US + Canada leads without listing
// every state twice.
var regionCountries = map[string][]string{
	"north america": {"united states", "canada", "mexico"},
	"europe":        {"united kingdom", "ireland", "germany", "france", "netherlands", "spain", "italy", "switzerland", "sweden", "norway", "denmark", "finland", "poland", "portugal", "belgium", "austria"},
	"western europe": {"united kingdom", "ireland", "germany", "france", "netherlands", "spain", "italy", "switzerland", "portugal", "belgium", "austria"},
	"eastern europe": {"poland"},
	"nordics":        {"sweden", "norway", "denmark", "finland"},
	"benelux":        {"belgium", "netherlands"},
	"dach":           {"germany", "austria", "switzerland"},
	"emea":           {"united kingdom", "ireland", "germany", "france", "netherlands", "spain", "italy", "switzerland", "sweden", "norway", "denmark", "finland", "poland", "portugal", "belgium", "austria", "united arab emirates", "israel", "south africa"},
	"apac":           {"australia", "new zealand", "singapore", "india", "japan", "south korea"},
	"southeast asia": {"singapore"},
	"latam":          {"brazil", "mexico"},
	"mena":           {"united arab emirates", "israel"},
}

// aliasesForTarget returns the match phrases for one target: its country-alias
// list if we know the country, a region expansion if it's a multi-country
// region, otherwise the target string itself (covers a specific metro the user
// typed).
func aliasesForTarget(target string) []string {
	key := canonical(target)
	if key == "" {
		return nil
	}
	if aliases, ok := countryAliases[key]; ok {
		return aliases
	}
	if countries, ok := regionCountries[key]; ok {
		seen := map[string]struct{}{}
		var phrases []string
		for _, country := range countries {
			list := countryAliases[country]
			if len(list) == 0 {
				list = []string{country}
			}
			for _, alias := range list {
				if _, dup := seen[alias]; dup {
					continue
				}
				seen[alias] = struct{}{}
				phrases = append(phrases, alias)
			}
		}
		return phrases
	}
	// Reverse lookup: user typed "US", "USA", "London", "Bengaluru", etc.
	for _, aliases := range countryAliases {
		for _, alias := range aliases {
			if canonical(alias) == key {
				return aliases
			}
		}
	}
	return []string{target}
}

// matchesTargetLocation reports whether a lead should be kept for the given
// target locations. No targets => keep everything (feature off). Blank/unknown
// location => keep (allow unknown). Otherwise keep only when the location
// matches a target's aliases.
func matchesTargetLocation(location string, targets []string) bool {
	if len(targets) == 0 {
		return true
	}
	haystack := canonical(location)
	if haystack == "" {
		return true
	}
	for _, target := range targets {
		for _, alias := range aliasesForTarget(target) {
			if containsPhrase(haystack, alias) {
				return true
			}
		}
	}
	return false
}

// inRegion is the engine's location gate, now backed by Omentir's alias-aware
// matcher. Kept as a thin wrapper so engine.go/candidate.go call sites are
// unchanged.
func inRegion(location string, regions []string) bool {
	return matchesTargetLocation(location, regions)
}
