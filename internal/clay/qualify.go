package clay

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// MatchResult is a formula cell: TRUE, FALSE, or SKIP with reason (missing data).
// Mirrors Clay formula columns in the company-fit gate workflow.
type MatchResult struct {
	// OK is true only for TRUE. FALSE and SKIP are both not OK.
	OK bool
	// Skip is true when the input was missing (do not treat as hard FALSE).
	Skip bool
	// Reason is human-readable ("industry match", "SKIP: no industry data", …).
	Reason string
}

func matchTrue(reason string) MatchResult  { return MatchResult{OK: true, Reason: reason} }
func matchFalse(reason string) MatchResult { return MatchResult{OK: false, Reason: reason} }
func matchSkip(reason string) MatchResult {
	return MatchResult{OK: false, Skip: true, Reason: "SKIP: " + reason}
}

// ICPCriteria is the lookup row for company + person fit (Table 1 in the Clay workflow).
// Sourced from the campaign ICP already stored on the business profile / campaign.
// Size is CompanySizes only (SMB / Mid Market / Enterprise) — no employee_min/max.
type ICPCriteria struct {
	Industries      []string
	IndustryEntries []campaign.IndustryEntry // optional; drives software-buyer gate
	CompanySizes    []string                 // SMB | Mid Market | Enterprise (and Startup)
	Regions         []string                 // concrete countries
	Exclusions      []string                 // company names / keywords to block
	Competitors     []string
	// EndMarkets / NeedTriggers: company must look like a real buyer, not title-only.
	EndMarkets       []string
	NeedTriggers     []string
	// ObservableProxies: public About/website stand-ins used at company-first pull.
	// When set, company-fit prefers these for search+gate; person gate still uses NeedTriggers.
	ObservableProxies []string
	JobChangeMaxDays  int
	TargetTitles      []string
}

// CriteriaFromExport maps a Clay ExportRequest (already built from campaign ICP)
// into the qualification criteria used by the company-fit gate.
func CriteriaFromExport(exp *ExportRequest) ICPCriteria {
	if exp == nil {
		return ICPCriteria{JobChangeMaxDays: 150}
	}
	days := exp.JobChangeMaxDays
	if days <= 0 {
		days = 150
	}
	return ICPCriteria{
		Industries:        append([]string{}, exp.Industries...),
		IndustryEntries:   append([]campaign.IndustryEntry{}, exp.IndustryEntries...),
		CompanySizes:      append([]string{}, exp.CompanySizes...),
		Regions:           append([]string{}, exp.Regions...),
		Exclusions:        append([]string{}, exp.ExcludeCompanies...),
		Competitors:       append([]string{}, exp.CompetitorURLs...), // URLs still useful as substring blocks
		EndMarkets:        append([]string{}, exp.EndMarkets...),
		NeedTriggers:      append([]string{}, exp.NeedTriggers...),
		ObservableProxies: append([]string{}, exp.ObservableProxies...),
		JobChangeMaxDays:  days,
		TargetTitles:      append([]string{}, exp.Titles...),
	}
}

// QualifyDecision is the STEP 4 final gate output.
type QualifyDecision struct {
	// Qualified is true only when both company_fit and person_fit are TRUE.
	Qualified bool
	// Label is "QUALIFIED" or "SKIPPED: …".
	Label string
	// FailReasons lists each failing / skip reason (for Clay-style audit).
	FailReasons []string

	IndustryMatch   MatchResult
	SizeMatch       MatchResult
	RegionMatch     MatchResult
	NotExcluded     MatchResult
	NeedTriggerMatch MatchResult
	TitleMatch      MatchResult
	SignalRecency   MatchResult

	CompanyFit bool
	PersonFit  bool
}

// QualifyLead runs the company-fit AND person-signal gate.
// A lead only qualifies when BOTH company_fit and person_fit are true.
//
// Policy when enrichment is missing:
//   - industry: name/title CompanyICPFit fallback (never free-pass for clear non-ICP)
//   - size / HQ region: soft-pass when empty (Clay people search already applied
//     size/geo filters; free search rarely returns enriched fields). When fields
//     ARE present, BETWEEN / IN checks are hard fail.
//   - exclusions / competitors: always hard-checked
//   - need_triggers: fail-closed — empty About or unmet triggers never auto-pass
//
// When enrichment is present and wrong (e.g. shipping container co in UK while
// ICP is US SaaS), the lead is SKIPPED with an explicit reason.
func QualifyLead(icp ICPCriteria, lead PersonLead) QualifyDecision {
	d := QualifyDecision{}

	d.IndustryMatch = industryMatch(icp, lead)
	d.SizeMatch = sizeMatch(icp, lead)
	d.RegionMatch = regionMatch(icp, lead)
	d.NotExcluded = notExcluded(icp, lead)
	// Same-product sellers fail not_excluded-style gate (buyer vs competitor).
	if d.NotExcluded.OK && isCompetitorProductSeller(icp, lead) {
		d.NotExcluded = matchFalse("company sells same product category (competitor, not buyer)")
	}
	d.NeedTriggerMatch = needTriggerMatch(icp, lead)
	d.TitleMatch = titleMatch(icp, lead)
	d.SignalRecency = signalRecencyMatch(icp, lead)

	// company_fit = industry AND size AND region AND not_excluded AND need_trigger
	// Any SKIP propagates as not-OK (lead is not QUALIFIED).
	d.CompanyFit = d.IndustryMatch.OK && d.SizeMatch.OK && d.RegionMatch.OK &&
		d.NotExcluded.OK && d.NeedTriggerMatch.OK
	d.PersonFit = d.TitleMatch.OK && d.SignalRecency.OK

	var fails []string
	appendFail := func(m MatchResult) {
		if !m.OK && m.Reason != "" {
			fails = append(fails, m.Reason)
		}
	}
	appendFail(d.IndustryMatch)
	appendFail(d.SizeMatch)
	appendFail(d.RegionMatch)
	appendFail(d.NotExcluded)
	appendFail(d.NeedTriggerMatch)
	appendFail(d.TitleMatch)
	appendFail(d.SignalRecency)
	d.FailReasons = fails

	if d.CompanyFit && d.PersonFit {
		d.Qualified = true
		d.Label = "QUALIFIED"
		return d
	}
	if len(fails) == 0 {
		d.Label = "SKIPPED: failed company/person fit"
		return d
	}
	d.Label = "SKIPPED: " + strings.Join(fails, "; ")
	return d
}

// FilterQualified keeps only leads that pass QualifyLead.
// Non-qualified leads are dropped (caller may log decision.Label).
func FilterQualified(icp ICPCriteria, leads []PersonLead) (pass []PersonLead, skipped []QualifyDecision) {
	for _, lead := range leads {
		dec := QualifyLead(icp, lead)
		if dec.Qualified {
			pass = append(pass, lead)
			continue
		}
		skipped = append(skipped, dec)
	}
	return pass, skipped
}

// FilterQualifiedAgainstExport is a convenience wrapper for discovery callers
// that already hold an ExportRequest.
func FilterQualifiedAgainstExport(exp *ExportRequest, leads []PersonLead) (pass []PersonLead, skipped []QualifyDecision) {
	return FilterQualified(CriteriaFromExport(exp), leads)
}

// ─── STEP 3 match columns ───────────────────────────────────────────────────

func industryMatch(icp ICPCriteria, lead PersonLead) MatchResult {
	industry := strings.TrimSpace(lead.CompanyIndustry)
	desc := strings.TrimSpace(lead.CompanyDescription)
	allow := icp.Industries
	nameBlob := strings.ToLower(strings.Join([]string{
		lead.Title, lead.CompanyName, lead.CompanyDomain,
	}, " "))

	// Prefer enriched industry / description.
	if industry != "" || desc != "" {
		blob := strings.ToLower(industry + " " + desc)

		// Universal noise (almost never the ICP for any B2B product): staffing,
		// trainers. Finance/hardware blocks are ICP-relative — see nonBuyerModelReason.
		if why := nonBuyerModelReason(icp, blob+" "+nameBlob); why != "" {
			return matchFalse(why)
		}

		if !industryContainsAny(blob, allow) {
			if industry != "" {
				return matchFalse(fmt.Sprintf("industry %q not in ICP", industry))
			}
			return matchFalse("company description does not match ICP industries")
		}

		// ICP-relative quality (no LLM):
		//  • Product helps SaaS / software cos → company must look like software product co
		//  • Product helps a vertical (banks, hospitals) → company in that vertical OK;
		//    if requires_software_buyer, still reject pure non-buyers / ops noise
		//  • Mixed ICP (SaaS + Financial Services) → software cos always OK; vertical
		//    cos only if they look like buyers of software (not random sector tag)
		shape := classifyICPShape(icp)
		switch shape {
		case icpShapeSoftwareCos:
			// e.g. ICP = B2B SaaS, Developer Tools → show SaaS, not lenders/hardware
			if !looksLikeSoftwareProductCompany(blob, industry) {
				return matchFalse(fmt.Sprintf(
					"ICP targets software companies; %q is not a software product company",
					industryOrSector(industry, allow)))
			}
		case icpShapeVerticalBuyers:
			// e.g. ICP = Financial Services only (user sells *into* banks/lenders).
			// Sector match is enough. Only tighten if ICP explicitly sets
			// requires_software_buyer on industry_entries.
			if explicitRequiresSoftwareBuyer(icp) && !looksLikeSoftwareBuyer(blob, industry) {
				return matchFalse(fmt.Sprintf(
					"ICP requires software buyers in this vertical; company is not one (%q)",
					industryOrSector(industry, allow)))
			}
		case icpShapeMixed:
			// e.g. B2B SaaS + Financial Services + Technology
			// Pass if software product co OR (vertical match + software buyer signal).
			sw := looksLikeSoftwareProductCompany(blob, industry)
			buyer := looksLikeSoftwareBuyer(blob, industry)
			if !sw && !buyer {
				return matchFalse(fmt.Sprintf(
					"ICP mixed SaaS+vertical: need software product co or software buyer, not sector tags alone (%q)",
					industryOrSector(industry, allow)))
			}
		default:
			if softwareBuyerRequired(icp, blob, industry) && !looksLikeSoftwareBuyer(blob, industry) {
				return matchFalse(fmt.Sprintf(
					"industry %q matches sector but company is not a software buyer",
					industryOrSector(industry, allow)))
			}
		}
		return matchTrue("industry match")
	}

	if len(allow) == 0 {
		return matchTrue("no ICP industries configured")
	}

	// No enrichment: name/title heuristics only.
	if blocked, why := companyHardBlocked(lead.Title, lead.CompanyName, lead.CompanyDomain); blocked {
		return matchFalse(why)
	}
	if why := nonBuyerModelReason(icp, nameBlob); why != "" {
		return matchFalse(why)
	}
	shape := classifyICPShape(icp)
	if ok, why := signalstore.CompanyICPFit(lead.Title, lead.CompanyName, lead.CompanyDomain, allow); ok {
		lowWhy := strings.ToLower(why)
		if strings.Contains(lowWhy, "matches icp") || strings.Contains(lowWhy, "b2b") || strings.Contains(lowWhy, "tech icp") {
			return matchTrue(why)
		}
		if strings.Contains(lowWhy, "unknown") {
			// People-first soft-pass for pure software ICP short brands.
			// Mixed ICP is stricter without enrichment.
			if shape == icpShapeMixed {
				if hasB2BNameMarker(nameBlob) || hasStrongSoftwareBuyerSignal(nameBlob) {
					return matchTrue("company looks B2B/tech without industry enrich")
				}
				return matchFalse("company industry unknown - cannot verify ICP fit")
			}
			return matchTrue(why)
		}
		return matchTrue(why)
	}
	if shape == icpShapeMixed {
		if hasB2BNameMarker(nameBlob) {
			return matchTrue("company name looks B2B/tech ICP")
		}
		return matchFalse("no company industry data - cannot verify mixed ICP fit")
	}
	return matchTrue("industry unknown - Clay industry filter assumed")
}

// explicitRequiresSoftwareBuyer is true only when industry_entries set the flag.
func explicitRequiresSoftwareBuyer(icp ICPCriteria) bool {
	for _, e := range icp.IndustryEntries {
		if e.RequiresSoftwareBuyer != nil && *e.RequiresSoftwareBuyer {
			return true
		}
	}
	return false
}

// icpShape describes who the USER sells to (from their ICP industries).
type icpShape int

const (
	icpShapeUnknown icpShape = iota
	icpShapeSoftwareCos  // sell into SaaS / software product companies
	icpShapeVerticalBuyers // sell into a vertical (banks, hospitals, …)
	icpShapeMixed          // SaaS + verticals together
)

// classifyICPShape is the core of user-oriented fitting (no LLM):
// count software-native labels vs pure verticals on the campaign ICP.
func classifyICPShape(icp ICPCriteria) icpShape {
	sw, vert := 0, 0
	for _, ind := range icp.Industries {
		if isSoftwareNativeIndustry(ind) || isSaaSLabel(ind) {
			sw++
			continue
		}
		if isPureOperatorVertical(ind) {
			vert++
		}
	}
	for _, e := range icp.IndustryEntries {
		if isSoftwareNativeIndustry(e.Industry) || isSaaSLabel(e.Industry) {
			sw++
		} else if isPureOperatorVertical(e.Industry) {
			vert++
		}
	}
	switch {
	case sw > 0 && vert > 0:
		return icpShapeMixed
	case sw > 0:
		return icpShapeSoftwareCos
	case vert > 0:
		return icpShapeVerticalBuyers
	default:
		return icpShapeUnknown
	}
}

func isSaaSLabel(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	return strings.Contains(low, "saas") || strings.Contains(low, "b2b software") ||
		low == "b2b" || strings.Contains(low, "software company")
}

// icpExpectsSoftwareBuyers: vertical ICPs / requires_software_buyer flags.
func icpExpectsSoftwareBuyers(icp ICPCriteria) bool {
	for _, e := range icp.IndustryEntries {
		if e.RequiresSoftwareBuyer != nil && *e.RequiresSoftwareBuyer {
			return true
		}
		if isPureOperatorVertical(e.Industry) {
			return true
		}
	}
	for _, ind := range icp.Industries {
		if isPureOperatorVertical(ind) {
			return true
		}
	}
	return softwareBuyerGateActive(icp)
}

// nonBuyerModelReason is ICP-relative. Same company can be good for one user and
// bad for another:
//   • User sells to SaaS → reject pure lenders / hardware OEMs
//   • User sells to banks/lenders → allow finance cos; still reject staffing noise
// No LLM.
func nonBuyerModelReason(icp ICPCriteria, blob string) string {
	blob = strings.ToLower(blob)
	softwareProduct := hasStrongSoftwareBuyerSignal(blob)
	shape := classifyICPShape(icp)
	financeICP := icpListsFinanceVertical(icp)
	hardwareICP := icpListsHardwareVertical(icp)

	// Always-off noise for almost every B2B product ICP (not vertical-specific).
	for _, m := range []string{
		"bench sales", "bench marketing", "staffing", "recruiting firm",
		"recruitment agency", "talent agency", "placement agency",
		"contract staffing", "it staffing", "body shop", "body-shop",
		"sales trainer", "sales training", "revenue growth trainer",
		"sales kickoff speaker", "sales coach", "sales coaching",
		"keynote speaker", "linkedin training", "sales navigator training",
		"sales partner", "channel partner agency", "affiliate marketing agency",
	} {
		if strings.Contains(blob, m) {
			return "outside ICP model (" + m + ")"
		}
	}

	// Hardware: only reject when ICP is not targeting hardware/manufacturing.
	if !hardwareICP && !softwareProduct {
		for _, m := range []string{
			"hardware", "fleet hardware", "telematics", "iot device", "iot hardware",
			"electronics manufacturing", "computer hardware", "semiconductor",
			"vehicle tracking", "gps tracker", "fleet management device",
			"onboard computer", "dashcam manufacturer",
		} {
			if strings.Contains(blob, m) {
				return "hardware/devices company outside ICP (" + m + ")"
			}
		}
	}

	// Name-level non-software brands when ICP wants software cos (general, not one user).
	// Works even when Clay returns name-only rows (no description).
	if (shape == icpShapeSoftwareCos || shape == icpShapeMixed) && !softwareProduct {
		if companyNameLooksNonSoftware(blob) {
			return "company name does not look like a software product company"
		}
	}

	// Lending / capital pure operators: reject only when ICP is software-cos or
	// mixed (user wants SaaS/software buyers) — NOT when ICP is finance vertical
	// (user sells into lenders/capital firms).
	if !financeICP || shape == icpShapeSoftwareCos || shape == icpShapeMixed {
		if !softwareProduct {
			// For software-cos / mixed ICP: pure finance operators are wrong leads.
			if shape == icpShapeSoftwareCos || shape == icpShapeMixed {
				for _, m := range []string{
					"equipment finance", "equipment financing", "equipment lending",
					"asset finance", "commercial lending", "business lending",
					"direct lender", "specialty finance", "patient financial services",
					"medical financing", "credit administration", "loan servicing",
					"loan servicer", "mortgage lender", "private credit fund",
				} {
					if strings.Contains(blob, m) {
						return "finance operator outside software ICP (" + m + ")"
					}
				}
				for _, m := range []string{" capital", "capital ", " lending", " nbfc"} {
					if strings.Contains(blob, m) {
						return "capital/lending company outside software ICP"
					}
				}
			}
		}
	}

	// Pure operator ops language: always reject when ICP expects software buyers
	// or software cos — unless software product language present.
	if !softwareProduct && (shape == icpShapeSoftwareCos || shape == icpShapeMixed) {
		if looksLikePureOperator(blob) {
			return "sector operator outside software ICP"
		}
	}
	// Vertical-buyer ICP: still reject pure operators from *other* verticals
	// (e.g. hospitals when ICP is only financial services) via industryContainsAny.
	return ""
}

func icpListsFinanceVertical(icp ICPCriteria) bool {
	for _, ind := range icp.Industries {
		low := strings.ToLower(ind)
		if strings.Contains(low, "financial") || strings.Contains(low, "banking") ||
			strings.Contains(low, "fintech") || strings.Contains(low, "insurance") ||
			strings.Contains(low, "lending") || strings.Contains(low, "capital market") {
			return true
		}
	}
	for _, e := range icp.IndustryEntries {
		low := strings.ToLower(e.Industry)
		if strings.Contains(low, "financial") || strings.Contains(low, "banking") ||
			strings.Contains(low, "fintech") {
			return true
		}
	}
	return false
}

func icpListsHardwareVertical(icp ICPCriteria) bool {
	for _, ind := range icp.Industries {
		low := strings.ToLower(ind)
		if strings.Contains(low, "hardware") || strings.Contains(low, "manufacturing") ||
			strings.Contains(low, "electronics") || strings.Contains(low, "devices") {
			return true
		}
	}
	return false
}

// looksLikeSoftwareProductCompany: builds/sells software (SaaS, platform, fintech product).
func looksLikeSoftwareProductCompany(blob, industry string) bool {
	if isSoftwareNativeIndustry(industry) {
		// Industry alone is weak (IT Services can be staffing). Block if name/model says otherwise.
		if companyNameLooksNonSoftware(blob) && !hasStrongSoftwareBuyerSignal(blob) {
			return false
		}
		return true
	}
	return hasStrongSoftwareBuyerSignal(blob)
}

// companyNameLooksNonSoftware catches name-only noise for software-oriented ICPs
// without hardcoding one founder's vertical denylist.
func companyNameLooksNonSoftware(blob string) bool {
	blob = strings.ToLower(blob)
	// Token / phrase markers in company or title blob.
	for _, m := range []string{
		" capital", "capital ", " finance", " lending", " bank ",
		" credit union", "nbfc", "mortgage",
		" consulting", "consultancy", " partners llc", " partner agency",
		" sales partner", "staffing", "recruiting",
		" training", " coach", " speaker",
	} {
		if strings.Contains(blob, m) {
			return true
		}
	}
	// Company names ending with Capital / Finance / Bank / Lending.
	fields := strings.Fields(strings.ReplaceAll(blob, "|", " "))
	if len(fields) > 0 {
		last := fields[len(fields)-1]
		switch last {
		case "capital", "finance", "lending", "bank", "banks", "credit", "mortgage",
			"consulting", "consultancy", "staffing", "recruiting":
			return true
		}
	}
	return false
}

// softwareBuyerGateActive is true when the ICP includes pure operator verticals
// (or explicit requires_software_buyer entries) so name-only soft-pass is unsafe.
func softwareBuyerGateActive(icp ICPCriteria) bool {
	for _, e := range icp.IndustryEntries {
		label := strings.TrimSpace(e.Industry)
		if label == "" {
			continue
		}
		if e.RequiresSoftwareBuyer != nil {
			if *e.RequiresSoftwareBuyer {
				return true
			}
			continue
		}
		if isPureOperatorVertical(label) {
			return true
		}
	}
	for _, ind := range icp.Industries {
		if isPureOperatorVertical(ind) {
			return true
		}
	}
	return false
}

func hasB2BNameMarker(blob string) bool {
	blob = strings.ToLower(blob)
	// Tight markers only — "systems" / bare "digital" match too many non-SaaS brands.
	for _, m := range []string{
		"saas", "software", "fintech", "cloud", "platform",
		"devops", "mlops", "cyber", "analytics",
		"b2b", "startup", "labs", ".ai",
		"data infra", "devtools", "dev tools",
	} {
		if strings.Contains(blob, m) {
			return true
		}
	}
	return false
}

func industryOrSector(industry string, allow []string) string {
	if strings.TrimSpace(industry) != "" {
		return industry
	}
	if len(allow) > 0 {
		return allow[0]
	}
	return "unknown"
}

// softwareBuyerRequired is true when a sector match alone is insufficient —
// the company must also look like a software/tech buyer (not a pure operator).
func softwareBuyerRequired(icp ICPCriteria, blob, companyIndustry string) bool {
	// Company already tagged as software-native → no extra gate.
	if isSoftwareNativeIndustry(companyIndustry) {
		return false
	}
	// Pure operator vertical on the company (Financial Services, Healthcare, …)
	// ALWAYS requires a real software-buyer signal. Do NOT skip this gate just
	// because the marketing description contains "technology" and the ICP also
	// lists "Technology" — that was the Concord false-positive path.
	if isPureOperatorVertical(companyIndustry) {
		return true
	}
	// Only treat software-native ICP labels as a free pass when they match the
	// company INDUSTRY field (not fluffy description text).
	if matchedSoftwareNativeAllow(companyIndustry, icp.Industries) {
		return false
	}
	// Explicit industry_entries from ICP generation.
	if len(icp.IndustryEntries) > 0 {
		for _, e := range icp.IndustryEntries {
			label := strings.TrimSpace(e.Industry)
			if label == "" {
				continue
			}
			if !industryLabelInBlob(blob, label) && !industryLabelsOverlap(companyIndustry, label) {
				continue
			}
			if e.RequiresSoftwareBuyer != nil {
				return *e.RequiresSoftwareBuyer
			}
			// Entry present without flag: default true for pure verticals.
			return !isSoftwareNativeIndustry(label)
		}
	}
	// Legacy flat industries only: pure operator verticals require software buyer.
	return isPureOperatorVertical(companyIndustry) || matchedPureOperatorAllow(blob, icp.Industries)
}

// matchedSoftwareNativeAllow checks whether the company industry field itself
// matches a software-native ICP allow label. Description text is intentionally
// ignored ("technology-driven solutions" must not count as industry=Technology).
func matchedSoftwareNativeAllow(companyIndustry string, allow []string) bool {
	co := strings.ToLower(strings.TrimSpace(companyIndustry))
	if co == "" {
		return false
	}
	for _, ind := range allow {
		if !isSoftwareNativeIndustry(ind) {
			continue
		}
		if industryLabelsOverlap(co, ind) || industryLabelInBlob(co, ind) {
			return true
		}
	}
	return false
}

func matchedPureOperatorAllow(blob string, allow []string) bool {
	for _, ind := range allow {
		if isSoftwareNativeIndustry(ind) {
			continue
		}
		if isPureOperatorVertical(ind) && industryLabelInBlob(blob, ind) {
			return true
		}
	}
	return false
}

func industryLabelInBlob(blob, label string) bool {
	label = strings.ToLower(strings.TrimSpace(label))
	if label == "" {
		return false
	}
	if strings.Contains(blob, label) {
		return true
	}
	for _, tok := range strings.Fields(label) {
		if len(tok) >= 4 && strings.Contains(blob, tok) {
			return true
		}
	}
	return false
}

func industryLabelsOverlap(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.Contains(a, b) || strings.Contains(b, a)
}

// looksLikeSoftwareBuyer is true when industry/description suggests the company
// sells or buys software/tech (not a pure sector operator).
func looksLikeSoftwareBuyer(blob, companyIndustry string) bool {
	// Strong product/software evidence wins (loan origination SOFTWARE platform).
	if hasStrongSoftwareBuyerSignal(blob) {
		return true
	}
	// Pure operator ops language without product evidence
	// ("credit administration", "$60B under administration", …).
	if looksLikePureOperator(blob) {
		return false
	}
	if isSoftwareNativeIndustry(companyIndustry) {
		return true
	}
	return false
}

func isSoftwareNativeIndustry(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return false
	}
	natives := []string{
		"saas", "b2b saas", "software", "software development", "developer tools",
		"devtools", "technology, information and internet", "information technology",
		"fintech", "martech", "salestech", "hrtech", "edtech", "healthtech", "insurtech",
		"artificial intelligence", "machine learning", "cybersecurity", "cloud",
		"enterprise software", "internet", "computer software", "it services",
		"technology",
	}
	for _, n := range natives {
		if low == n || strings.Contains(low, n) {
			return true
		}
	}
	return false
}

// isPureOperatorVertical flags sector labels that often match non-software operators
// on LinkedIn (loan servicers, hospitals, banks, manufacturers, …).
func isPureOperatorVertical(s string) bool {
	if isSoftwareNativeIndustry(s) {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return false
	}
	// Fintech/healthtech already handled as software-native above.
	verticals := []string{
		"financial services", "banking", "bank", "insurance", "credit",
		"loan servicing", "loan servicer", "mortgage", "capital markets",
		"healthcare", "hospital", "hospitality", "manufacturing", "retail",
		"real estate", "construction", "logistics", "transportation",
		"education", "government", "professional services", "legal services",
		"accounting", "oil & gas", "oil and gas", "mining", "agriculture",
		"utilities", "telecommunications", "media", "wholesale",
	}
	for _, v := range verticals {
		if low == v || strings.Contains(low, v) {
			return true
		}
	}
	return false
}

// looksLikePureOperator detects credit admins / loan servicers / banks / hospitals
// etc. even when marketing copy says "technology-driven".
func looksLikePureOperator(blob string) bool {
	blob = strings.ToLower(blob)
	markers := []string{
		// Concord-class: credit admin / loan servicing operators
		"credit administration", "credit admin", "loan servicing", "loan servicer",
		"under administration", "under admin", "accounts under administration",
		"asset-backed finance", "asset backed finance", "loan administration",
		"credit originators", "servicing for institutional",
		"mortgage servicing", "loan portfolio servicing",
		"payment processing for lenders", "billion under administration",
		// Traditional finance operators (not fintech product cos)
		"commercial bank", "retail bank", "private bank", "credit union",
		"insurance carrier", "insurance company", "life insurance",
		// Healthcare / education operators
		"hospital network", "acute care hospital", "nursing home",
		"school district", "university campus",
		// Industrial / logistics pure ops
		"shipping container", "freight forward", "port operator",
	}
	for _, m := range markers {
		if strings.Contains(blob, m) {
			return true
		}
	}
	// "$Xb under administration" / "billion under administration"
	if strings.Contains(blob, "under administration") ||
		(strings.Contains(blob, "billion") && strings.Contains(blob, "administration")) {
		return true
	}
	return false
}

// hasStrongSoftwareBuyerSignal requires product/software evidence — not vague
// "technology-driven" marketing or "technology investor" (that's the PE firm).
func hasStrongSoftwareBuyerSignal(blob string) bool {
	blob = strings.ToLower(blob)
	signals := []string{
		"saas", "software company", "software vendor", "software platform",
		"enterprise software", "software product", "sells software",
		"b2b saas", "cloud software", "subscription software",
		"workflow software", "analytics software", "loan origination software",
		"fintech platform", "fintech company", "fintech startup",
		"developer tools", "api platform", "api-first", "api first",
		"product-led", "product led growth",
		"machine learning platform", "ai platform", "mlops",
		"devops platform", "cybersecurity platform", "cybersecurity software",
		// Clear product language
		"our software", "our platform", "our saas", "software that",
		"platform for", "saas for", "cloud platform",
	}
	for _, s := range signals {
		if strings.Contains(blob, s) {
			return true
		}
	}
	// Standalone "software" / "saas" still count (product cos).
	for _, tok := range []string{" saas ", " saas,", "saas ", " software ", " software,", "software "} {
		padded := " " + blob + " "
		if strings.Contains(padded, tok) {
			return true
		}
	}
	return false
}

// hasSoftwareBuyerSignal is kept for callers; delegates to strong signals.
func hasSoftwareBuyerSignal(blob string) bool {
	return hasStrongSoftwareBuyerSignal(blob)
}

// companyHardBlocked is true for clear non-ICP verticals readable from
// title/company/domain without full enrichment (shipping, realty, bank, …).
// Name markers run FIRST so false-positive ICP hits (e.g. "ai" inside
// "container") cannot soft-pass a logistics company.
func companyHardBlocked(title, company, domain string) (bool, string) {
	blob := strings.ToLower(strings.Join([]string{title, company, domain}, " "))
	for _, m := range []string{
		// Logistics / shipping / containers
		"shipping container", "container lines", "container shipping",
		"container services", "universal container", "maritime shipping",
		"freight shipping", "cargo shipping", "port operations",
		"container logistics", " container ",
		// Hospitality / F&B (not B2B SaaS buyers for sales tools)
		"hotel", "hotels", "motel", "resort", "catering",
		// Consumer mortgage / traditional lenders (name-level)
		"mortgage company", "mortgage", "realty", "real estate",
		// Industrial / wholesale noise often leaking past free Clay search
		" bootz", "bootz ", "payroll and accountancy",
	} {
		if m == " container " {
			// Word-ish: "container" not substring of something else.
			if strings.Contains(blob, "container") {
				return true, "company outside ICP industries (container)"
			}
			continue
		}
		if strings.Contains(blob, m) {
			return true, "company outside ICP industries (" + strings.TrimSpace(m) + ")"
		}
	}

	// Reuse CompanyICPFit hard rejects only (outside vertical / no employer).
	// "does not match" / false "ai" hits are NOT used as free-pass here.
	ok, why := signalstore.CompanyICPFit(title, company, domain, signalstore.DefaultB2BICPIndustries())
	if ok {
		return false, ""
	}
	low := strings.ToLower(why)
	if strings.Contains(low, "outside icp") ||
		strings.Contains(low, "no real company") ||
		strings.Contains(low, "self-employed") ||
		strings.Contains(low, "location, not a company") {
		return true, why
	}
	return false, ""
}

func sizeMatch(icp ICPCriteria, lead PersonLead) MatchResult {
	// Size is SMB / Mid Market / Enterprise labels only (no employee_min/max).
	if len(icp.CompanySizes) == 0 {
		return matchTrue("no size criteria")
	}

	lo, hi := sizeBounds(icp)
	if lo <= 0 && hi <= 0 {
		return matchTrue("no size criteria")
	}

	count := lead.CompanyEmployeeCount
	if count <= 0 {
		// Try parse from size label if present ("51-200").
		if n, ok := parseEmployeeCount(lead.CompanySizeLabel); ok {
			count = n
		}
	}
	if count <= 0 {
		// Headcount not on the person row — primary size gate already ran at
		// Clay people search (company_sizes). Internal name denylist may still
		// reject obvious oversized brands; never surface that list in the reason.
		if hi > 0 && hi < 5000 && oversizedEmployerName(lead.CompanyName) {
			// User-facing: plain size fail only — no mega-list / no headcount.
			return matchFalse(sizeFailReason(icp, 0))
		}
		return matchTrue("size via people-search filter")
	}

	// hi == 0 means no upper limit (enterprise).
	if count < lo || (hi > 0 && count > hi) {
		return matchFalse(sizeFailReason(icp, count))
	}
	return matchTrue("size match")
}

// sizeFailReason is the only user-facing size skip text.
// Never mentions mega lists or internal denylists. Prefer market labels over raw numbers.
func sizeFailReason(icp ICPCriteria, count int) string {
	labels := strings.Join(icp.CompanySizes, ", ")
	if labels == "" {
		labels = "ICP company size"
	}
	// When we have a real headcount, keep it for audit; when 0, size-only reason.
	if count > 0 {
		return fmt.Sprintf("company size does not match %s", labels)
	}
	return fmt.Sprintf("company size does not match %s", labels)
}

// oversizedEmployerName is an INTERNAL safety net only (not shown in UI reasons).
// True for well-known employers that are never SMB/Mid when headcount is missing.
func oversizedEmployerName(company string) bool {
	name := strings.ToLower(strings.TrimSpace(company))
	if name == "" {
		return false
	}
	// Internal only — never concatenate these into SKIPPED labels.
	mega := []string{
		"new relic", "salesforce", "service now", "servicenow", "workday",
		"snowflake", "databricks", "atlassian", "hubspot", "zendesk",
		"microsoft", "google", "alphabet", "amazon", "aws", "meta platforms",
		"facebook", "apple", "oracle", "sap ", " sap", "ibm", "adobe",
		"cisco", "intel", "nvidia", "uber", "airbnb", "stripe", "twilio",
		"zoom video", "zoom ", "splunk", "elastic", "datadog", "mongodb",
		"crowdstrike", "okta", "palo alto", "vmware", "dell ", "hp enterprise",
		"accenture", "deloitte", "pwc", "kpmg", "ey ", "infosys", "tcs",
		"wipro", "cognizant", "capgemini", "epam",
		"gong.io", "gong", "outreach.io", "salesloft",
		"rightmove", "reed elsevier", "relx",
		"epicor", "oracle netsuite", "netsuite",
		"job&talent", "job and talent",
		"docebo", "mapbox", "launchdarkly", "launch darkly", "teachable",
	}
	for _, m := range mega {
		if len(m) < 3 {
			continue
		}
		if name == m || strings.Contains(name, m) || strings.Contains(m, name) {
			return true
		}
	}
	return false
}

func regionMatch(icp ICPCriteria, lead PersonLead) MatchResult {
	regions := concreteRegions(icp.Regions)
	if len(regions) == 0 {
		return matchTrue("no region criteria")
	}
	country := strings.TrimSpace(lead.CompanyHQCountry)
	if country == "" {
		// Soft-pass without HQ enrichment (same rationale as size). Hard fail
		// only when HQ country is known and outside ICP regions.
		return matchTrue("SKIP: no region data (search filter assumed)")
	}
	if countryInRegions(country, regions) {
		return matchTrue("region match")
	}
	return matchFalse(fmt.Sprintf("HQ country %q not in ICP regions", country))
}

// needTriggerMatch answers: does this company actually need the product?
// Title match is not enough — About/industry must support a configured need trigger.
//
// Fail-closed (not soft-pass): empty About or empty triggers must NOT silently
// qualify CFOs at wrong-fit companies. Skip = not OK in QualifyLead (same as hard fail
// for qualification; UI can still surface "needs review" via FailReasons).
//
// Matching order: observable proxies (public About language) → need_triggers → end_markets.
func needTriggerMatch(icp ICPCriteria, lead PersonLead) MatchResult {
	proxies := usableNeedTriggers(icp.ObservableProxies)
	triggers := usableNeedTriggers(icp.NeedTriggers)
	if len(triggers) == 0 {
		// Fall back to end_markets as weak need language if triggers unset.
		triggers = usableNeedTriggers(icp.EndMarkets)
	}
	if len(proxies) == 0 && len(triggers) == 0 {
		// No config = cannot claim ICP fit on need. Fail closed so discovery
		// does not ignore step-3 need triggers that failed to load/persist.
		return matchSkip("need triggers not configured on campaign ICP")
	}

	desc := strings.TrimSpace(lead.CompanyDescription)
	industry := strings.TrimSpace(lead.CompanyIndustry)
	blob := strings.ToLower(strings.Join([]string{
		desc, industry, lead.CompanyName, lead.Title,
	}, " "))

	if desc == "" {
		// Without About we cannot verify usage-based billing / need — do not auto-pass.
		return matchSkip("no company about — cannot verify need triggers")
	}

	// Prefer observable proxies first — they are the public stand-ins for hidden triggers.
	if len(proxies) > 0 && matchNeedTriggers(blob, proxies) {
		return matchTrue("observable proxy matched in company about")
	}
	if len(triggers) > 0 && matchNeedTriggers(blob, triggers) {
		return matchTrue("need trigger matched in company about")
	}
	// End-market language can still pass if triggers are very specific and about is partial.
	if len(icp.EndMarkets) > 0 && matchNeedTriggers(blob, usableNeedTriggers(icp.EndMarkets)) {
		return matchTrue("end-market matched in company about")
	}
	return matchFalse("company about does not match need triggers (title-only is not enough)")
}

func usableNeedTriggers(in []string) []string {
	var out []string
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		// Placeholders from hardenGeneratedICP — ignore until user edits.
		if strings.Contains(low, "edit:") || strings.Contains(low, "add concrete") {
			continue
		}
		out = append(out, t)
	}
	return out
}

// matchNeedTriggers is a lightweight multi-token matcher (no LLM).
// A trigger matches if a substantial keyword from it appears in the company blob.
func matchNeedTriggers(blob string, triggers []string) bool {
	blob = strings.ToLower(blob)
	if blob == "" {
		return false
	}
	// Stopwords that alone must not pass a trigger.
	stop := map[string]bool{
		"a": true, "an": true, "the": true, "and": true, "or": true, "of": true,
		"to": true, "for": true, "in": true, "on": true, "with": true, "own": true,
		"their": true, "that": true, "this": true, "who": true, "companies": true,
		"company": true, "teams": true, "team": true, "using": true, "uses": true,
		"product": true, "products": true, "software": true, "platform": true,
	}
	for _, t := range triggers {
		tokens := strings.Fields(strings.ToLower(t))
		var content []string
		for _, tok := range tokens {
			tok = strings.Trim(tok, ".,;:()[]\"'")
			if len(tok) < 3 || stop[tok] {
				continue
			}
			content = append(content, tok)
		}
		if len(content) == 0 {
			continue
		}
		// Require majority of content tokens (or at least 2 if trigger is long).
		hits := 0
		for _, tok := range content {
			if strings.Contains(blob, tok) {
				hits++
			}
		}
		need := 1
		if len(content) >= 3 {
			need = (len(content) + 1) / 2 // ceil half
		}
		if hits >= need {
			return true
		}
		// Phrase-ish: first two content tokens in order.
		if len(content) >= 2 {
			phrase := content[0] + " " + content[1]
			if strings.Contains(blob, phrase) {
				return true
			}
		}
	}
	return false
}

func notExcluded(icp ICPCriteria, lead PersonLead) MatchResult {
	name := strings.ToLower(strings.TrimSpace(lead.CompanyName))
	if name == "" {
		return matchFalse("empty company name")
	}
	domain := strings.ToLower(strings.TrimSpace(lead.CompanyDomain))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimPrefix(domain, "www.")
	if i := strings.Index(domain, "/"); i >= 0 {
		domain = domain[:i]
	}
	// Host without TLD for soft brand match (chargebee.com → chargebee).
	domainBrand := domain
	if i := strings.LastIndex(domainBrand, "."); i > 0 {
		domainBrand = domainBrand[:i]
		if j := strings.LastIndex(domainBrand, "."); j >= 0 {
			domainBrand = domainBrand[j+1:]
		}
	}
	liURL := strings.ToLower(strings.TrimSpace(lead.CompanyLinkedInURL))

	matchBlock := func(raw string) bool {
		ex := strings.ToLower(strings.TrimSpace(raw))
		if ex == "" {
			return false
		}
		exNorm := strings.ReplaceAll(ex, ".io", "")
		exNorm = strings.ReplaceAll(exNorm, ".com", "")
		exNorm = strings.ReplaceAll(exNorm, " ", "")
		nameNorm := strings.ReplaceAll(name, " ", "")
		if name == ex || strings.Contains(name, ex) || strings.Contains(ex, name) {
			return true
		}
		if len(exNorm) >= 4 && (strings.Contains(nameNorm, exNorm) || strings.Contains(exNorm, nameNorm)) {
			return true
		}
		if domain != "" && (domain == ex || strings.Contains(domain, ex) || strings.Contains(ex, domain) ||
			(len(domainBrand) >= 4 && (domainBrand == exNorm || strings.Contains(exNorm, domainBrand)))) {
			return true
		}
		if strings.Contains(ex, "linkedin.com") {
			slug := lastPathSegment(ex)
			if slug != "" && (strings.Contains(name, slug) || strings.Contains(liURL, slug)) {
				return true
			}
		}
		if liURL != "" && len(exNorm) >= 4 && strings.Contains(liURL, exNorm) {
			return true
		}
		return false
	}

	for _, ex := range icp.Exclusions {
		if matchBlock(ex) {
			return matchFalse("company in exclusions: " + strings.TrimSpace(ex))
		}
	}
	for _, c := range icp.Competitors {
		raw := strings.TrimSpace(c)
		if matchBlock(raw) {
			return matchFalse("company is a competitor: " + raw)
		}
	}
	// Title can carry competitor brands ("ex Outreach", "Apollo power user").
	title := strings.ToLower(strings.TrimSpace(lead.Title))
	for _, c := range icp.Competitors {
		c = strings.ToLower(strings.TrimSpace(c))
		c = strings.ReplaceAll(c, ".io", "")
		c = strings.ReplaceAll(c, ".com", "")
		if len(c) >= 4 && title != "" && strings.Contains(title, c) {
			return matchFalse("title references competitor: " + c)
		}
	}
	// Description naming a known competitor as "we" identity is rare; brand-in-about
	// alone is not enough (buyers mention competitors). Name/domain already covered.
	return matchTrue("not excluded")
}

// isCompetitorProductSeller is true when Clay About describes the company as
// *selling* the same product space the campaign is built around (need triggers /
// observable proxies), rather than *needing* that product as a buyer.
//
// Example: user sells usage-based billing → "Subscription billing platform for
// SaaS companies" is a competitor; "We use usage-based billing for our API"
// is a buyer. Rules-only on Clay description — no scrape, no heavy LLM.
//
// Templates require the product phrase itself in a seller pattern so ordinary
// SaaS cos ("workflow automation platform for revenue teams") are not blocked
// when the ICP product space is billing.
//
// Buyer override is product-anchored only ("we use <product>", not bare "using ")
// so sellers that say "using modern APIs" still fail as competitors.
func isCompetitorProductSeller(icp ICPCriteria, lead PersonLead) bool {
	desc := strings.ToLower(strings.TrimSpace(lead.CompanyDescription))
	if desc == "" {
		return false
	}

	var productPhrases []string
	seen := map[string]bool{}
	for _, src := range [][]string{icp.ObservableProxies, icp.NeedTriggers, icp.EndMarkets} {
		for _, t := range usableNeedTriggers(src) {
			low := strings.ToLower(strings.TrimSpace(t))
			if low == "" || len(low) < 6 || seen[low] {
				continue
			}
			// Prefer multi-word product phrases (e.g. "subscription billing").
			if len(strings.Fields(low)) < 2 {
				continue
			}
			seen[low] = true
			productPhrases = append(productPhrases, low)
		}
	}
	if len(productPhrases) == 0 {
		return false
	}

	for _, p := range productPhrases {
		// Strong seller: co claims to provide/sell this product. Always competitor.
		// Never cancelled by incidental "using " elsewhere in the About.
		strongSeller := []string{
			"we provide " + p,
			"we offer " + p,
			"we build " + p,
			"we sell " + p,
			"provides " + p,
			"offers " + p,
			"leading " + p,
			"our " + p + " platform",
			"our " + p + " software",
			"our " + p + " product",
		}
		for _, tmpl := range strongSeller {
			if strings.Contains(desc, tmpl) {
				return true
			}
		}

		// Weak seller phrasing (product as platform/software). Cancel only when
		// About clearly says they *use* that product (buyer), not sell it.
		weakSeller := []string{
			p + " platform",
			p + " software",
			p + " solution",
			p + " product",
			p + " for saas",
			p + " for software",
		}
		weakHit := false
		for _, tmpl := range weakSeller {
			if strings.Contains(desc, tmpl) {
				weakHit = true
				break
			}
		}
		if !weakHit {
			continue
		}
		if productAnchoredBuyer(desc, p) {
			// e.g. "We use a subscription billing platform for our API"
			continue
		}
		return true
	}
	return false
}

// productAnchoredBuyer is true when desc says the company uses/buys product phrase p.
// Bare "using " / "evaluate " without the product phrase do NOT match.
func productAnchoredBuyer(desc, productPhrase string) bool {
	p := strings.ToLower(strings.TrimSpace(productPhrase))
	if p == "" {
		return false
	}
	// Product-anchored only — never bare "using " / "evaluate ".
	patterns := []string{
		"we use " + p,
		"we use a " + p,
		"we use the " + p,
		"using " + p,
		"using a " + p,
		"using the " + p,
		"powered by " + p,
		"migrating to " + p,
		"switched to " + p,
		"looking for " + p,
		"looking for a " + p,
		"evaluate " + p,
		"evaluating " + p,
		"customer of " + p,
		"built on top of " + p,
		"our stack includes " + p,
	}
	for _, a := range patterns {
		if strings.Contains(desc, a) {
			return true
		}
	}
	return false
}

// IsCompetitorProductSellerForTest exposes isCompetitorProductSeller for unit tests.
func IsCompetitorProductSellerForTest(icp ICPCriteria, lead PersonLead) bool {
	return isCompetitorProductSeller(icp, lead)
}

func titleMatch(icp ICPCriteria, lead PersonLead) MatchResult {
	title := strings.TrimSpace(lead.Title)
	if title == "" {
		return matchFalse("empty person title")
	}
	if len(icp.TargetTitles) == 0 {
		return matchFalse("no target titles configured")
	}
	if titleMatchesICP(title, icp.TargetTitles) {
		return matchTrue("title match")
	}
	return matchFalse(fmt.Sprintf("title %q does not match ICP titles", title))
}

func signalRecencyMatch(icp ICPCriteria, lead PersonLead) MatchResult {
	kind := NormalizeSignalKind(lead.SignalKind)
	// Only job_change enforces the date window. hiring / icp_match pass.
	if kind != "" && kind != signalstore.KindJobChange {
		return matchTrue("signal " + kind + " has no recency window")
	}
	days := icp.JobChangeMaxDays
	if days <= 0 {
		days = 150
	}
	dateStr := strings.TrimSpace(lead.JobChangeDate)
	if dateStr == "" {
		// Clay free search sometimes omits start date after facet filter.
		// Treat missing date as soft-pass for job_change (search already applied
		// current_role_max_months_since_start_date). Hard fail only when date
		// is present and outside window.
		return matchTrue("job change date unknown - search window assumed")
	}
	if isWithinDays(dateStr, days) {
		return matchTrue(fmt.Sprintf("job change within %dd", days))
	}
	return matchFalse(fmt.Sprintf("job change older than %dd", days))
}

// ─── helpers ────────────────────────────────────────────────────────────────

func industryContainsAny(blob string, industries []string) bool {
	blob = strings.ToLower(blob)
	for _, ind := range industries {
		ind = strings.ToLower(strings.TrimSpace(ind))
		if ind == "" {
			continue
		}
		if strings.Contains(blob, ind) {
			return true
		}
		// Token overlap for multi-word (e.g. "Software Development" vs "software").
		for _, tok := range strings.Fields(ind) {
			if len(tok) >= 4 && strings.Contains(blob, tok) {
				return true
			}
		}
	}
	// Clay enum ↔ free-text ICP aliases
	aliases := map[string][]string{
		"software development": {"saas", "software", "b2b", "developer"},
		"technology, information and internet": {"tech", "saas", "ai", "internet", "software"},
		"financial services": {"fintech", "finance", "financial"},
		"information technology and services": {"it services", "technology", "software"},
	}
	for clayInd, keys := range aliases {
		if !strings.Contains(blob, clayInd) && !containsAny(blob, strings.Fields(clayInd)) {
			// also check if blob is the clay enum form
			if !strings.EqualFold(strings.TrimSpace(blob), clayInd) {
				continue
			}
		}
		for _, k := range keys {
			for _, ind := range industries {
				if strings.Contains(strings.ToLower(ind), k) || strings.Contains(k, strings.ToLower(ind)) {
					return true
				}
			}
		}
	}
	// Reverse: ICP industry maps to common Clay enums present in blob.
	for _, ind := range industries {
		for _, clayEnum := range mapIndustriesToClay([]string{ind}) {
			if strings.Contains(blob, strings.ToLower(clayEnum)) {
				return true
			}
		}
	}
	return false
}

func containsAny(blob string, toks []string) bool {
	for _, t := range toks {
		if len(t) >= 4 && strings.Contains(blob, strings.ToLower(t)) {
			return true
		}
	}
	return false
}

// sizeBounds returns [lo, hi] from company size labels only (SMB / Mid / Enterprise).
// employee_min / employee_max are ignored — product uses market labels alone.
// hi == 0 means no upper cap (enterprise).
func sizeBounds(icp ICPCriteria) (lo, hi int) {
	lo, hi = productSizeBounds(icp.CompanySizes)
	if lo <= 0 && hi == 0 {
		return 0, 0
	}
	if lo <= 0 {
		lo = 1
	}
	return lo, hi
}

// productSizeBounds implements the Scout ICP size ladder from labels alone.
// hi == 0 means no upper limit.
func productSizeBounds(sizes []string) (lo, hi int) {
	if len(sizes) == 0 {
		return 0, 0
	}
	var hasStartup, hasSMB, hasMid, hasEnt bool
	for _, s := range sizes {
		switch strings.ToLower(strings.TrimSpace(s)) {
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
	// Mid only → 250–500
	if hasMid && !hasSMB && !hasStartup && !hasEnt {
		return 250, 500
	}
	// Enterprise only → 500+ no cap
	if hasEnt && !hasSMB && !hasStartup && !hasMid {
		return 500, 0
	}
	// Enterprise mixed with smaller → open upper
	if hasEnt {
		lo = 1
		if hasMid && !hasSMB && !hasStartup {
			lo = 250
		}
		return lo, 0
	}
	// SMB / Startup only (no mid) → 1–250 (startup alone tighter)
	if (hasSMB || hasStartup) && !hasMid {
		if hasStartup && !hasSMB {
			return 1, 50
		}
		return 1, 250
	}
	// SMB + Mid (and/or Startup) → 1–500
	if hasSMB || hasMid || hasStartup {
		return 1, 500
	}
	return 0, 0
}

func companySizeBand(label string) (lo, hi int) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "startup":
		return 1, 50
	case "smb", "small", "small business":
		return 1, 250
	case "mid market", "mid-market", "midmarket", "mid":
		return 250, 500
	case "enterprise":
		return 500, 0 // 0 = no upper limit
	default:
		if n, ok := parseEmployeeCount(label); ok {
			if i := strings.Index(label, "-"); i >= 0 {
				a, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(label[:i]), ",", ""))
				bStr := strings.TrimSpace(label[i+1:])
				bStr = strings.TrimSuffix(bStr, "+")
				b, _ := strconv.Atoi(strings.ReplaceAll(bStr, ",", ""))
				if a > 0 {
					lo = a
				}
				if b > 0 {
					hi = b
				}
				return lo, hi
			}
			return n, n
		}
		return 1, 1 << 30
	}
}

func parseEmployeeCount(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	// "150", "1,001", "51-200" (use high end for upper-bound checks via midpoint)
	s = strings.ReplaceAll(s, ",", "")
	if i := strings.Index(s, "-"); i >= 0 {
		a, err1 := strconv.Atoi(strings.TrimSpace(s[:i]))
		bStr := strings.TrimSpace(s[i+1:])
		bStr = strings.TrimSuffix(bStr, "+")
		b, err2 := strconv.Atoi(bStr)
		if err1 == nil && err2 == nil && a > 0 {
			// Midpoint is fine for BETWEEN checks against wide ICP bands.
			return (a + b) / 2, true
		}
	}
	s = strings.TrimSuffix(s, "+")
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func concreteRegions(regions []string) []string {
	var out []string
	for _, r := range regions {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		low := strings.ToLower(r)
		if isVagueRegionName(low) {
			continue
		}
		out = append(out, normalizeCountryName(r))
	}
	return out
}

func countryInRegions(country string, regions []string) bool {
	c := strings.ToLower(normalizeCountryName(country))
	for _, r := range regions {
		r = strings.ToLower(normalizeCountryName(r))
		if c == r || strings.Contains(c, r) || strings.Contains(r, c) {
			return true
		}
		// Common aliases
		if countryAliasMatch(c, r) {
			return true
		}
	}
	return false
}

func countryAliasMatch(a, b string) bool {
	aliases := [][]string{
		{"united states", "usa", "us", "u.s.", "u.s.a.", "america"},
		{"united kingdom", "uk", "gb", "great britain", "england"},
	}
	for _, group := range aliases {
		inA, inB := false, false
		for _, g := range group {
			if a == g || strings.Contains(a, g) {
				inA = true
			}
			if b == g || strings.Contains(b, g) {
				inB = true
			}
		}
		if inA && inB {
			return true
		}
	}
	return false
}

func lastPathSegment(url string) string {
	url = strings.TrimSpace(strings.ToLower(url))
	url = strings.TrimSuffix(url, "/")
	if i := strings.LastIndex(url, "/"); i >= 0 && i+1 < len(url) {
		return url[i+1:]
	}
	return url
}

// ParseJobChangeAgeDays returns days since job_change_date, or -1 if unknown.
func ParseJobChangeAgeDays(dateStr string) int {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" {
		return -1
	}
	if len(dateStr) >= 10 {
		dateStr = dateStr[:10]
	}
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return -1
	}
	return int(time.Since(t).Hours() / 24)
}
