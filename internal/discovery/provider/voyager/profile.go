package voyager

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Profile vanity URLs look like:
//
//	https://www.linkedin.com/in/alexcramer/
//
// publicIdentifier / vanity = "alexcramer"
//
// Modern Voyager often 404s on legacy /identity/profiles/{vanity}/positions.
// Prefer: memberIdentity lookup → fsd_profile URN → profilePositionGroups.

// ProfileMemberIdentityPath resolves a vanity public id (alexcramer) to a dash profile
// (often includes experience / dateRange in the decorated payload).
func ProfileMemberIdentityPath(vanity string) string {
	id := strings.TrimSpace(vanity)
	if id == "" {
		return ""
	}
	// memberIdentity is the /in/{vanity} slug.
	q := url.Values{}
	q.Set("q", "memberIdentity")
	q.Set("memberIdentity", id)
	// Rich decoration so dateRange may appear in-line (best-effort; LinkedIn renames these).
	q.Set("decorationId", "com.linkedin.voyager.dash.deco.identity.profile.FullProfileWithEntities-93")
	return "/voyager/api/identity/dash/profiles?" + q.Encode()
}

// ProfileMemberIdentityLitePath is a smaller decoration if the full one 400s.
func ProfileMemberIdentityLitePath(vanity string) string {
	id := strings.TrimSpace(vanity)
	if id == "" {
		return ""
	}
	q := url.Values{}
	q.Set("q", "memberIdentity")
	q.Set("memberIdentity", id)
	return "/voyager/api/identity/dash/profiles?" + q.Encode()
}

// ProfilePositionGroupsPathVanity is the older positionGroups collection by vanity.
func ProfilePositionGroupsPathVanity(vanity string) string {
	id := strings.TrimSpace(vanity)
	if id == "" {
		return ""
	}
	enc := url.PathEscape(id)
	return "/voyager/api/identity/profiles/" + enc + "/positionGroups?count=20&start=0"
}

// ProfilePositionsPath tries the classic identity positions collection for a vanity public ID.
func ProfilePositionsPath(publicID string) string {
	id := strings.TrimSpace(publicID)
	if id == "" {
		return ""
	}
	enc := url.PathEscape(id)
	return "/voyager/api/identity/profiles/" + enc + "/positions?count=20&start=0"
}

// ProfileViewPath is a broader profile payload that often embeds experience.
func ProfileViewPath(publicID string) string {
	id := strings.TrimSpace(publicID)
	if id == "" {
		return ""
	}
	enc := url.PathEscape(id)
	return "/voyager/api/identity/profiles/" + enc + "/profileView"
}

// ProfilePositionGroupsPathURN uses the fsd_profile URN (ACo… form), not vanity.
// Example: urn:li:fsd_profile:ACoAABxxxx
func ProfilePositionGroupsPathURN(fsdProfileURN string) string {
	urn := strings.TrimSpace(fsdProfileURN)
	if urn == "" {
		return ""
	}
	if !strings.HasPrefix(urn, "urn:li:fsd_profile:") {
		urn = "urn:li:fsd_profile:" + strings.TrimPrefix(urn, "urn:li:fsd_profile:")
	}
	// Rest.li path encoding for complex keys.
	enc := url.PathEscape(urn)
	return "/voyager/api/identity/dash/profiles/" + enc + "/profilePositionGroups?count=20&start=0"
}

// ProfileCardsGraphQLPath is a best-effort GraphQL query for profile experience cards.
func ProfileCardsGraphQLPath(fsdProfileURN string) string {
	urn := strings.TrimSpace(fsdProfileURN)
	if urn == "" {
		return ""
	}
	if !strings.HasPrefix(urn, "urn:li:fsd_profile:") {
		urn = "urn:li:fsd_profile:" + urn
	}
	// Voyager GraphQL variable encoding.
	vars := fmt.Sprintf(`(profileUrn:%s)`, url.QueryEscape(urn))
	// queryId changes often; empty may still hit a default route on some clients.
	return "/voyager/api/graphql?includeWebMetadata=true&variables=" + url.QueryEscape(vars) +
		"&queryId=voyagerIdentityDashProfileCards.7f3c0c4c9c0f0c0e0a0b0c0d0e0f0a0b"
}

// PublicIDFromProfileURL extracts the vanity id from a linkedin.com/in/… URL.
//
//	https://www.linkedin.com/in/alexcramer/  →  alexcramer
//	https://www.linkedin.com/in/alexcramer?miniProfileUrn=… → alexcramer
func PublicIDFromProfileURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, "/")
	low := strings.ToLower(s)
	const marker = "/in/"
	idx := strings.Index(low, marker)
	if idx < 0 {
		// Bare vanity (already "alexcramer")
		if !strings.Contains(s, "/") && !strings.Contains(s, " ") {
			return s
		}
		return ""
	}
	rest := s[idx+len(marker):]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.EqualFold(rest, "headless") {
		return ""
	}
	return rest
}

// ExtractFsdProfileURN pulls urn:li:fsd_profile:ACo… from entity URNs or miniProfileUrn query params.
func ExtractFsdProfileURN(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Decode once if query-encoded.
	if strings.Contains(s, "%3A") || strings.Contains(s, "%3a") {
		if dec, err := url.QueryUnescape(s); err == nil {
			s = dec
		}
	}
	// Direct form
	if strings.HasPrefix(s, "urn:li:fsd_profile:") {
		id := strings.TrimPrefix(s, "urn:li:fsd_profile:")
		if i := strings.IndexAny(id, ",)"); i >= 0 {
			id = id[:i]
		}
		if id != "" {
			return "urn:li:fsd_profile:" + id
		}
	}
	// miniProfile → same member id prefix ACo…
	reMini := regexp.MustCompile(`urn:li:fs_miniProfile:([A-Za-z0-9_-]+)`)
	if m := reMini.FindStringSubmatch(s); len(m) == 2 {
		return "urn:li:fsd_profile:" + m[1]
	}
	re := regexp.MustCompile(`fsd_profile:([A-Za-z0-9_-]+)`)
	if m := re.FindStringSubmatch(s); len(m) == 2 {
		return "urn:li:fsd_profile:" + m[1]
	}
	// entityResultViewModel:(urn:li:fsd_profile:ACo…,
	re2 := regexp.MustCompile(`fsd_entityResultViewModel:\(urn:li:fsd_profile:([A-Za-z0-9_-]+)`)
	if m := re2.FindStringSubmatch(s); len(m) == 2 {
		return "urn:li:fsd_profile:" + m[1]
	}
	return ""
}

// ExtractFsdProfileURNFromMap looks at common search-card fields.
func ExtractFsdProfileURNFromMap(m map[string]any) string {
	if m == nil {
		return ""
	}
	for _, k := range []string{"entityUrn", "trackingUrn", "backendUrn", "*profile", "profileUrn", "actorTrackingUrn"} {
		if u := ExtractFsdProfileURN(strMap(m, k)); u != "" {
			return u
		}
	}
	// navigationUrl?miniProfileUrn=
	nav := strMap(m, "navigationUrl")
	if nav == "" {
		if nc, ok := m["navigationContext"].(map[string]any); ok {
			nav = strMap(nc, "url")
		}
	}
	if nav != "" {
		if u, err := url.Parse(nav); err == nil {
			if mp := u.Query().Get("miniProfileUrn"); mp != "" {
				if urn := ExtractFsdProfileURN(mp); urn != "" {
					return urn
				}
			}
		}
		if urn := ExtractFsdProfileURN(nav); urn != "" {
			return urn
		}
	}
	// image → nonEntityProfilePicture → *profile
	if img, ok := m["image"].(map[string]any); ok {
		if u := ExtractFsdProfileURNFromMap(img); u != "" {
			return u
		}
		if attrs, ok := img["attributes"].([]any); ok {
			for _, a := range attrs {
				am, ok := a.(map[string]any)
				if !ok {
					continue
				}
				if dd, ok := am["detailData"].(map[string]any); ok {
					if u := ExtractFsdProfileURNFromMap(dd); u != "" {
						return u
					}
					if nep, ok := dd["nonEntityProfilePicture"].(map[string]any); ok {
						if u := ExtractFsdProfileURN(strMap(nep, "*profile")); u != "" {
							return u
						}
						if u := ExtractFsdProfileURN(strMap(nep, "profileUrn")); u != "" {
							return u
						}
					}
				}
				if ddu, ok := am["detailDataUnion"].(map[string]any); ok {
					if nep, ok := ddu["nonEntityProfilePicture"].(map[string]any); ok {
						if u := ExtractFsdProfileURN(strMap(nep, "*profile")); u != "" {
							return u
						}
						if u := ExtractFsdProfileURN(strMap(nep, "profileUrn")); u != "" {
							return u
						}
					}
				}
			}
		}
	}
	return ""
}

// ExtractFsdProfileURNFromBody scans a full API JSON body for the first fsd_profile URN.
func ExtractFsdProfileURNFromBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	// Fast regex over raw body
	re := regexp.MustCompile(`urn:li:fsd_profile:([A-Za-z0-9_-]+)`)
	if m := re.FindSubmatch(body); len(m) == 2 {
		return "urn:li:fsd_profile:" + string(m[1])
	}
	re2 := regexp.MustCompile(`urn:li:fs_miniProfile:([A-Za-z0-9_-]+)`)
	if m := re2.FindSubmatch(body); len(m) == 2 {
		return "urn:li:fsd_profile:" + string(m[1])
	}
	return ""
}

// CurrentRole is the present experience entry with an optional start date.
type CurrentRole struct {
	Title    string
	Company  string
	Start    time.Time
	HasStart bool
	// Source describes how we found the role (positions | positionGroups | profileView).
	Source string
}

// ParseCurrentRoleFromProfileJSON walks a Voyager positions / profileView body
// and returns the best "current" (no end date) role with a start date when present.
func ParseCurrentRoleFromProfileJSON(body []byte) (CurrentRole, error) {
	if len(body) == 0 {
		return CurrentRole{}, fmt.Errorf("voyager: empty profile body")
	}
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return CurrentRole{}, fmt.Errorf("voyager: profile json: %w", err)
	}

	type cand struct {
		role  CurrentRole
		score int // prefer present + start + richer title
	}
	var best *cand

	consider := func(title, company string, start time.Time, hasStart, isPresent bool, source string) {
		title = strings.TrimSpace(title)
		company = strings.TrimSpace(company)
		if title == "" && company == "" {
			return
		}
		// Prefer present roles; skip clearly ended roles without present flag.
		if !isPresent && !hasStart {
			return
		}
		sc := 0
		if isPresent {
			sc += 10
		}
		if hasStart {
			sc += 5
		}
		if title != "" {
			sc += 2
		}
		if company != "" {
			sc += 1
		}
		r := CurrentRole{
			Title: title, Company: company, Start: start, HasStart: hasStart, Source: source,
		}
		if best == nil || sc > best.score {
			best = &cand{role: r, score: sc}
		}
	}

	walkJSONAny(root, func(m map[string]any) {
		// Pattern A: dateRange on position objects
		dr, hasDR := m["dateRange"].(map[string]any)
		if !hasDR {
			// Sometimes nested timePeriod
			dr, hasDR = m["timePeriod"].(map[string]any)
		}
		if !hasDR {
			return
		}
		start, hasStart := parseDatePart(dr["start"])
		end, hasEnd := parseDatePart(dr["end"])
		isPresent := !hasEnd || end.IsZero()
		if hasEnd && !end.IsZero() {
			isPresent = false
		}

		title := firstTextField(m, "title", "localizedName", "name")
		// Company may be nested.
		company := firstTextField(m, "companyName", "company")
		if company == "" {
			if c, ok := m["company"].(map[string]any); ok {
				company = firstTextField(c, "name", "universalName", "localizedName")
			}
		}
		if company == "" {
			if c, ok := m["companyUrnResolutionResult"].(map[string]any); ok {
				company = firstTextField(c, "name", "universalName")
			}
		}
		// Skip pure dateRange shells with no role identity.
		if title == "" && company == "" {
			return
		}
		// Heuristic: profile position $type
		typ := strings.ToLower(strMap(m, "$type"))
		source := "position"
		if strings.Contains(typ, "positiongroup") {
			source = "positionGroup"
		}
		if strings.Contains(typ, "profile") {
			source = "profile"
		}
		consider(title, company, start, hasStart, isPresent, source)
	})

	if best == nil {
		return CurrentRole{}, fmt.Errorf("voyager: no current role with dateRange found")
	}
	return best.role, nil
}

// RoleStartedWithin reports whether start is within the last maxDays (inclusive).
// maxDays <= 0 defaults to 90.
func RoleStartedWithin(start time.Time, hasStart bool, maxDays int, now time.Time) bool {
	if !hasStart || start.IsZero() {
		return false
	}
	if maxDays <= 0 {
		maxDays = 90
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	// Role starts in the future → ignore.
	if start.After(now.Add(24 * time.Hour)) {
		return false
	}
	// Month-only dates are stored as first of month; allow slight slack.
	cutoff := now.AddDate(0, 0, -maxDays)
	return !start.Before(cutoff.AddDate(0, 0, -3))
}

// DaysSinceStart returns whole days since start (-1 if unknown).
func DaysSinceStart(start time.Time, hasStart bool, now time.Time) int {
	if !hasStart || start.IsZero() {
		return -1
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	d := int(now.Sub(start).Hours() / 24)
	if d < 0 {
		return 0
	}
	return d
}

func parseDatePart(v any) (time.Time, bool) {
	if v == nil {
		return time.Time{}, false
	}
	m, ok := v.(map[string]any)
	if !ok {
		return time.Time{}, false
	}
	year := jsonInt(m["year"])
	month := jsonInt(m["month"])
	day := jsonInt(m["day"])
	if year < 1970 || year > 2100 {
		return time.Time{}, false
	}
	if month < 1 || month > 12 {
		month = 1
	}
	if day < 1 || day > 28 {
		day = 1 // safe for all months
	}
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC), true
}

func jsonInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case json.Number:
		i, _ := t.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(t))
		return i
	default:
		return 0
	}
}

func firstTextField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := strMap(m, k); s != "" {
			return s
		}
		// TextViewModel
		if nested, ok := m[k].(map[string]any); ok {
			if s := strMap(nested, "text"); s != "" {
				return s
			}
			if s := strMap(nested, "name"); s != "" {
				return s
			}
		}
	}
	return ""
}

func strMap(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func walkJSONAny(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, child := range t {
			walkJSONAny(child, fn)
		}
	case []any:
		for _, child := range t {
			walkJSONAny(child, fn)
		}
	}
}

// SanitizePublicID trims vanity ids from /in/{vanity} URLs.
func SanitizePublicID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	// If a full URL slipped through, extract vanity.
	if strings.Contains(strings.ToLower(id), "/in/") {
		id = PublicIDFromProfileURL(id)
	}
	id = strings.ReplaceAll(id, " ", "")
	return id
}
