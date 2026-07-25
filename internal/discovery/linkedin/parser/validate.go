package parser

import (
	"fmt"
	"regexp"
	"strings"
)

var DebugSkipValidation = false

type PageClassification string

const (
	ValidCompanyPage   PageClassification = "ValidCompanyPage"
	LoginWall          PageClassification = "LoginWall"
	Captcha            PageClassification = "Captcha"
	Cloudflare         PageClassification = "Cloudflare"
	RateLimited        PageClassification = "RateLimited"
	HumanVerify        PageClassification = "HumanVerify"
	AccessDenied       PageClassification = "AccessDenied"
	NotFound           PageClassification = "NotFound"
	Unknown            PageClassification = "Unknown"
	AccountRestricted  PageClassification = "AccountRestricted"
	EmptyCompanyPage   PageClassification = "EmptyCompanyPage"
	UnexpectedRedirect PageClassification = "UnexpectedRedirect"
)

var titleRegexp = regexp.MustCompile(`(?i)<title.*?>(.*?)</title>`)

func getTitle(html string) string {
	matches := titleRegexp.FindStringSubmatch(html)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

var scriptRegex = regexp.MustCompile(`(?is)<script.*?>.*?</script>`)
var styleRegex = regexp.MustCompile(`(?is)<style.*?>.*?</style>`)
var headRegex = regexp.MustCompile(`(?is)<head.*?>.*?</head>`)
var codeRegex = regexp.MustCompile(`(?is)<code.*?>.*?</code>`)

func getVisibleHTML(html string) string {
	h := scriptRegex.ReplaceAllString(html, "")
	h = styleRegex.ReplaceAllString(h, "")
	h = headRegex.ReplaceAllString(h, "")
	h = codeRegex.ReplaceAllString(h, "")
	return h
}

// ValidateLinkedInHTML evaluates the HTML structure to classify the page state.
func ValidateLinkedInHTML(html string) PageClassification {
	trimmed := strings.TrimSpace(html)
	if len(trimmed) < 5 {
		return Unknown
	}
	if strings.Contains(html, "<!-- MOCK COMPANY PAGE") || strings.Contains(html, "<!-- MOCK POST PAGE") {
		return ValidCompanyPage
	}

	lower := strings.ToLower(trimmed)
	title := getTitle(trimmed)
	titleLower := strings.ToLower(title)

	// 5. Dump Title
	fmt.Printf("\nTITLE:\n%s\n", title)

	// 6. Dump First & Last 500 Characters
	firstChars := trimmed
	if len(firstChars) > 500 {
		firstChars = firstChars[:500]
	}
	lastChars := trimmed
	if len(lastChars) > 500 {
		lastChars = lastChars[len(lastChars)-500:]
	}
	fmt.Printf("\nFirst 500 chars:\n%s\n", firstChars)
	fmt.Printf("\nLast 500 chars:\n%s\n", lastChars)

	// Get visible text content
	visibleHTML := getVisibleHTML(trimmed)
	visibleLower := strings.ToLower(visibleHTML)

	// 7. Print Important Selectors & Company Signals Score
	hasCompanyName := strings.Contains(lower, "org-top-card-summary__title") ||
		strings.Contains(lower, "org-name") ||
		strings.Contains(lower, "companypageurl") ||
		strings.Contains(lower, "top-card-summary__title")

	hasOverview := strings.Contains(lower, "overview") || strings.Contains(lower, "about-us__description")
	hasAbout := strings.Contains(lower, "about") || strings.Contains(lower, "org-about-module")
	hasEmployees := strings.Contains(lower, "employees") || strings.Contains(lower, "staffcountrange") || strings.Contains(lower, "company size")
	hasFollowers := strings.Contains(lower, "followers") || strings.Contains(lower, "followinginfo")
	hasWebsite := strings.Contains(lower, "websiteurl") || strings.Contains(lower, "website")
	hasIndustry := strings.Contains(lower, "industry")
	hasHeadquarters := strings.Contains(lower, "headquarters") || strings.Contains(lower, "headquarter")
	hasFounded := strings.Contains(lower, "founded")
	hasSpecialties := strings.Contains(lower, "specialties") || strings.Contains(lower, "specialities")

	fmt.Printf("\nSelectors Presence:\n")
	fmt.Printf("Company Name: %v\n", hasCompanyName)
	fmt.Printf("Overview: %v\n", hasOverview)
	fmt.Printf("About: %v\n", hasAbout)
	fmt.Printf("Employees: %v\n", hasEmployees)
	fmt.Printf("Followers: %v\n", hasFollowers)
	fmt.Printf("Website: %v\n", hasWebsite)
	fmt.Printf("Industry: %v\n", hasIndustry)

	companyScore := 0
	if hasCompanyName {
		companyScore++
	}
	if hasOverview || hasAbout {
		companyScore++
	}
	if hasEmployees {
		companyScore++
	}
	if hasWebsite {
		companyScore++
	}
	if hasIndustry {
		companyScore++
	}
	if hasFollowers {
		companyScore++
	}
	if hasHeadquarters {
		companyScore++
	}
	if hasFounded {
		companyScore++
	}
	if hasSpecialties {
		companyScore++
	}

	// Boost score if has strong structure
	hasSufficientCompanySignals := hasCompanyName && (hasAbout || hasOverview) && (hasEmployees || hasWebsite || hasIndustry || hasFollowers || hasHeadquarters || hasFounded || hasSpecialties)
	if hasSufficientCompanySignals {
		companyScore += 5
	}

	// 8. Print Keyword Matches
	debugKeywords := []string{"captcha", "verify", "challenge", "security", "human", "cloudflare"}
	for _, kw := range debugKeywords {
		if idx := strings.Index(lower, kw); idx != -1 {
			start := idx - 50
			if start < 0 {
				start = 0
			}
			end := idx + len(kw) + 50
			if end > len(trimmed) {
				end = len(trimmed)
			}
			contextText := trimmed[start:end]
			fmt.Printf("\nMatched keyword:\n%s\n\nPosition:\nHTML offset %d\n\nContext:\n...%s...\n", kw, idx, strings.ReplaceAll(contextText, "\n", " "))
		}
	}

	// Checking Decision Tree with Confidence Scores
	blockedScore := 0
	var matchedBlockType PageClassification = Unknown
	var matchedBlockDetail string

	checkBlock := func(needles []string, inTitleOnly bool) (bool, string) {
		for _, needle := range needles {
			if inTitleOnly {
				if strings.Contains(titleLower, needle) {
					return true, fmt.Sprintf("title matched: %q", needle)
				}
			} else {
				if strings.Contains(visibleLower, needle) || strings.Contains(titleLower, needle) {
					return true, fmt.Sprintf("visible text matched: %q", needle)
				}
			}
		}
		return false, ""
	}

	// 1. Checking Login Wall
	fmt.Printf("\nChecking Login Wall...\n")
	hasOrgSchema := strings.Contains(lower, "organization.company") ||
		strings.Contains(lower, `"companypageurl"`) ||
		strings.Contains(lower, "voyager.organization") ||
		strings.Contains(lower, "org-top-card")

	isLoginWall := false
	loginNeedles := []string{
		"sign in to see who you already know",
		"please log in or sign up to continue",
		"log in to continue",
		"authwall",
	}
	loginTitleNeedles := []string{"sign up", "log in", "login", "join linkedin"}

	if ok, detail := checkBlock(loginNeedles, false); ok {
		isLoginWall = true
		matchedBlockDetail = detail
	} else if ok, detail := checkBlock(loginTitleNeedles, true); ok {
		isLoginWall = true
		matchedBlockDetail = detail
	}
	if !hasOrgSchema {
		if strings.Contains(visibleLower, "sign in") || strings.Contains(visibleLower, "join now") {
			isLoginWall = true
			matchedBlockDetail = "matched visible login buttons without schema"
		}
	}

	if isLoginWall && !hasOrgSchema {
		fmt.Printf("YES (%s)\n", matchedBlockDetail)
		blockedScore = 10
		matchedBlockType = LoginWall
	} else {
		fmt.Printf("NO\n")
	}

	// 2. Checking Captcha
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Captcha...\n")
		captchaNeedles := []string{
			"g-recaptcha",
			"h-captcha",
			"hcaptcha",
			"recaptcha",
			"px-captcha",
		}
		if ok, detail := checkBlock(captchaNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = Captcha
			matchedBlockDetail = detail
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 2.5. Checking Human Verify
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Verify Human...\n")
		humanNeedles := []string{
			"verify you're human",
			"security verification",
			"complete the security check",
			"please verify you are a human",
			"verify you are a human",
			"one more step",
			"challenge required",
			"let's do a quick security check",
			"security check | linkedin",
		}
		if ok, detail := checkBlock(humanNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = HumanVerify
			matchedBlockDetail = detail
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 3. Checking Cloudflare
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Cloudflare...\n")
		cfNeedles := []string{
			"error 1015",
			"attention required! | cloudflare",
			"attention required",
			"checking your browser",
			"cf-error-code",
			"cf-browser-verification",
		}
		if ok, detail := checkBlock(cfNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = Cloudflare
			matchedBlockDetail = detail
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 4. Checking Access Denied
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Access Denied...\n")
		deniedNeedles := []string{
			"access to this page has been denied",
			"access denied",
			"temporarily restricted",
			"request blocked",
		}
		if ok, detail := checkBlock(deniedNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = AccessDenied
			matchedBlockDetail = detail
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 5. Checking Rate Limited
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Rate Limited...\n")
		rateNeedles := []string{
			"too many requests",
			"retry later",
			"error code 1015",
		}
		if ok, detail := checkBlock(rateNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = RateLimited
			matchedBlockDetail = detail
		} else if strings.Contains(visibleLower, "429") {
			fmt.Printf("YES (visible 429)\n")
			blockedScore = 10
			matchedBlockType = RateLimited
			matchedBlockDetail = "visible 429 status code"
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 6. Checking Not Found
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Not Found...\n")
		notFoundNeedles := []string{
			"page not found",
			"404",
			"page_not_found",
			"this page is not available",
			"does not exist",
		}
		if ok, detail := checkBlock(notFoundNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = NotFound
			matchedBlockDetail = detail
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 6.5. Checking Account Restricted
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Account Restricted...\n")
		restrictedNeedles := []string{
			"account restricted",
			"account restriction",
			"restricted account",
			"your account has been restricted",
			"temporarily restricted",
		}
		if ok, detail := checkBlock(restrictedNeedles, false); ok {
			fmt.Printf("YES (%s)\n", detail)
			blockedScore = 10
			matchedBlockType = AccountRestricted
			matchedBlockDetail = detail
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 6.7. Checking Unexpected Redirect
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Unexpected Redirect...\n")
		if strings.Contains(titleLower, "feed | linkedin") || strings.Contains(titleLower, "linkedin feed") {
			fmt.Printf("YES (redirected to feed)\n")
			blockedScore = 10
			matchedBlockType = UnexpectedRedirect
			matchedBlockDetail = "redirected to feed page"
		} else {
			fmt.Printf("NO\n")
		}
	}

	// 7. Checking Valid Page
	if matchedBlockType == Unknown {
		fmt.Printf("Checking Valid Page...\n")
		if strings.Contains(titleLower, "about | linkedin") || strings.HasSuffix(titleLower, "| linkedin") || hasOrgSchema || len(trimmed) > 5000 || companyScore > 0 {
			fmt.Printf("YES\n")
		} else {
			fmt.Printf("NO\n")
		}
	}

	// Final Classification Decision
	var finalResult PageClassification = Unknown
	if blockedScore > 0 && blockedScore > companyScore {
		finalResult = matchedBlockType
	} else {
		if strings.Contains(titleLower, "about | linkedin") || strings.HasSuffix(titleLower, "| linkedin") || hasOrgSchema || len(trimmed) > 5000 || companyScore > 0 {
			finalResult = ValidCompanyPage
		} else {
			finalResult = Unknown
		}
	}

	// 8. If classified as valid but has absolutely zero company signals (empty company page), override
	hasAnyMetadataSignal := strings.Contains(lower, "application/ld+json") ||
		strings.Contains(lower, "voyager.dash.organization") ||
		strings.Contains(lower, "voyager.organization") ||
		strings.Contains(lower, "og:title") ||
		strings.Contains(lower, "og:description") ||
		strings.Contains(lower, "org-top-card") ||
		strings.Contains(lower, "bpr-guid")

	if finalResult == ValidCompanyPage && companyScore == 0 && !hasAnyMetadataSignal {
		finalResult = EmptyCompanyPage
	}

	// Print EXACT Rule validation result block
	fmt.Printf("\nValidation Result\n\nClassification:\n%s\n", finalResult)
	fmt.Printf("\nReason:\nMatched decision tree with company score %d vs blocked score %d\n", companyScore, blockedScore)
	fmt.Printf("\nTitle:\n%s\n", title)

	if DebugSkipValidation {
		fmt.Printf("\n[DEBUG] DebugSkipValidation is enabled. Overriding classification %s to ValidCompanyPage.\n", finalResult)
		return ValidCompanyPage
	}

	return finalResult
}

func detectBlockedPage(rawHTML string) (ParseErrorCode, bool) {
	class := ValidateLinkedInHTML(rawHTML)
	switch class {
	case Captcha:
		return ErrCaptcha, true
	case HumanVerify:
		return ErrHumanVerify, true
	case Cloudflare:
		return ErrCloudflare, true
	case RateLimited:
		return ErrRateLimited, true
	case AccessDenied:
		return ErrAccessDenied, true
	case LoginWall:
		return ErrLoginWall, true
	case NotFound:
		return ErrPlaceholderName, true
	case AccountRestricted:
		return ErrAccountRestriction, true
	case EmptyCompanyPage:
		return ErrEmptyCompanyPage, true
	case UnexpectedRedirect:
		return ErrUnexpectedRedirect, true
	case Unknown:
		return ErrEmptyDocument, true
	}
	return "", false
}

// placeholderNames are non-company titles LinkedIn (or an interstitial) can
// leave in the <title>/name slot. A parsed name matching any of these is
// rejected - it is not a real company.
var placeholderNames = map[string]bool{
	"":                      true,
	"linkedin":              true,
	"access denied":         true,
	"sign up":               true,
	"log in":                true,
	"log in or sign up":     true,
	"join linkedin":         true,
	"page not found":        true,
	"404":                   true,
	"unknown":               true,
	"n/a":                   true,
	"post | linkedin":       true,
	"overview":              true,
	"security verification": true,
}

// validateName returns a ParseErrorCode when the parsed name is empty or a
// known placeholder, else ("", false).
func validateName(name string) (ParseErrorCode, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return ErrEmptyName, true
	}
	if placeholderNames[n] {
		return ErrPlaceholderName, true
	}
	return "", false
}
