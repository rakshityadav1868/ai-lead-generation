package campaign

import "strings"

// Size band product ladder (labels only — no employee_min/max):
//
//	SMB + Mid Market → 1 – 500
//	Mid Market only  → 250 – 500
//	SMB only         → 1 – 250
//	Enterprise only  → 500+ (Max == 0 means open-ended)
//	Enterprise + smaller → from that lo, open upper

// EmployeeBand is an inclusive headcount range. Max==0 means no upper limit.
type EmployeeBand struct {
	Min int
	Max int // 0 = open-ended
}

// ProductSizeBand returns the single [min,max] headcount band for the selected
// company size labels. Unknown/empty → zero band (no constraint).
func ProductSizeBand(sizes []CompanySize) EmployeeBand {
	var hasStartup, hasSMB, hasMid, hasEnt bool
	for _, s := range sizes {
		switch strings.ToLower(strings.TrimSpace(string(s))) {
		case "startup":
			hasStartup = true
		case "smb", "small", "small business":
			hasSMB = true
		case "mid market", "mid-market", "midmarket", "mid":
			hasMid = true
		case "enterprise":
			hasEnt = true
		}
	}
	if !hasStartup && !hasSMB && !hasMid && !hasEnt {
		return EmployeeBand{}
	}
	// Mid only → 250–500
	if hasMid && !hasSMB && !hasStartup && !hasEnt {
		return EmployeeBand{Min: 250, Max: 500}
	}
	// Enterprise only → 500+
	if hasEnt && !hasSMB && !hasStartup && !hasMid {
		return EmployeeBand{Min: 500, Max: 0}
	}
	// Enterprise + smaller → open upper
	if hasEnt {
		lo := 1
		if hasMid && !hasSMB && !hasStartup {
			lo = 250
		}
		return EmployeeBand{Min: lo, Max: 0}
	}
	// SMB / Startup only
	if (hasSMB || hasStartup) && !hasMid {
		if hasStartup && !hasSMB {
			return EmployeeBand{Min: 1, Max: 50}
		}
		return EmployeeBand{Min: 1, Max: 250}
	}
	// SMB + Mid (+ Startup) → 1–500
	return EmployeeBand{Min: 1, Max: 500}
}

// DiscoverySizeRanges maps market labels to provider-friendly employee range
// strings. Apollo uses "min,max" (e.g. "201,500"). Clay-style "201-500" also
// returned via ClayStyle flag.
//
// These are applied at people/company SEARCH time — primary size filter.
func DiscoverySizeRanges(sizes []CompanySize) []string {
	b := ProductSizeBand(sizes)
	if b.Min <= 0 && b.Max == 0 {
		return nil
	}
	// Discrete bands that cover the product range (provider enums).
	type band struct {
		label string
		min   int
		max   int // 0 open
	}
	all := []band{
		{"1,10", 1, 10},
		{"11,50", 11, 50},
		{"51,200", 51, 200},
		{"201,500", 201, 500},
		{"501,1000", 501, 1000},
		{"1001,5000", 1001, 5000},
		{"5001,10000", 5001, 10000},
		{"10001,", 10001, 0}, // open upper for some APIs
	}
	lo, hi := b.Min, b.Max
	if lo <= 0 {
		lo = 1
	}
	var out []string
	for _, bd := range all {
		bhi := bd.max
		if bhi == 0 {
			bhi = 1 << 30
		}
		wantHi := hi
		if wantHi == 0 {
			wantHi = 1 << 30
		}
		// overlap?
		if bd.min <= wantHi && bhi >= lo {
			out = append(out, bd.label)
		}
	}
	return out
}

// SizeFailReason is the only user-facing size skip text (no mega-list wording).
func SizeFailReason(sizes []CompanySize) string {
	if len(sizes) == 0 {
		return "company size does not match ICP"
	}
	parts := make([]string, 0, len(sizes))
	for _, s := range sizes {
		parts = append(parts, string(s))
	}
	return "company size does not match " + strings.Join(parts, ", ")
}

// HeadcountInBand reports whether count is inside the product band for sizes.
// count<=0 → unknown (caller decides soft-pass vs fail).
func HeadcountInBand(sizes []CompanySize, count int) (inBand, known bool) {
	if count <= 0 {
		return false, false
	}
	b := ProductSizeBand(sizes)
	if b.Min <= 0 && b.Max == 0 {
		return true, true // no size constraint
	}
	if count < b.Min {
		return false, true
	}
	if b.Max > 0 && count > b.Max {
		return false, true
	}
	return true, true
}
