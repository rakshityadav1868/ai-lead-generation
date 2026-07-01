package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

type SessionManager struct {
	profilePath string
	debug       bool
}

func NewSessionManager(profilePath string, debug bool) *SessionManager {
	return &SessionManager{
		profilePath: profilePath,
		debug:       debug,
	}
}

// Validate checks if the persistent Chrome profile has an active LinkedIn session.
//
// Strategy:
//  1. Navigate to https://www.linkedin.com/feed/
//  2. If the current URL contains /feed/ → session is VALID
//  3. If redirected to /uas/login or /checkpoint → session EXPIRED
//
// No fallbacks. No cookies.json. No LI_AT.
// The caller must re-login manually via the configured Chrome profile if the session expires.
func (sm *SessionManager) Validate(b browser.Browser) error {
	// Parse profile path for logging
	var userDataDir, profileDir string
	if sm.profilePath != "" {
		cleaned := filepath.Clean(sm.profilePath)
		// Tilde expansion
		if strings.HasPrefix(cleaned, "~/") {
			home, _ := os.UserHomeDir()
			cleaned = filepath.Join(home, cleaned[2:])
		} else if strings.HasPrefix(cleaned, "~") {
			home, _ := os.UserHomeDir()
			cleaned = filepath.Join(home, cleaned[1:])
		}
		cleaned = filepath.Clean(cleaned)

		if strings.Contains(cleaned, "Library/Application Support/Google/Chrome") {
			userDataDir = filepath.Dir(cleaned)
			profileDir = filepath.Base(cleaned)
		} else {
			userDataDir = cleaned
			profileDir = "Default"
		}
	}

	// 1. Audit target profile folder
	var cookiesExists bool
	var cookiesSize int64
	var loginDataExists bool

	if sm.profilePath != "" {
		cPath1 := filepath.Join(userDataDir, profileDir, "Cookies")
		cPath2 := filepath.Join(userDataDir, profileDir, "Network", "Cookies")
		if fi, err := os.Stat(cPath1); err == nil {
			cookiesExists = true
			cookiesSize = fi.Size()
		} else if fi, err := os.Stat(cPath2); err == nil {
			cookiesExists = true
			cookiesSize = fi.Size()
		}

		ldPath := filepath.Join(userDataDir, profileDir, "Login Data")
		if _, err := os.Stat(ldPath); err == nil {
			loginDataExists = true
		}
	}

	startupURL, _ := b.CurrentURL()
	cookiesBeforeNav, _ := b.Cookies()
	var hasLiAtBefore bool
	var hasJSessionBefore bool
	for _, c := range cookiesBeforeNav {
		if c.Name == "li_at" {
			hasLiAtBefore = true
		}
		if c.Name == "JSESSIONID" {
			hasJSessionBefore = true
		}
	}

	fmt.Println("====================================================")
	fmt.Println("Detailed Session Audit Info:")
	fmt.Printf("Resolved User Data Dir:            %s\n", userDataDir)
	fmt.Printf("Resolved Profile Directory:        %s\n", profileDir)
	fmt.Printf("Cookies File Exists on Disk:       %t (size: %d bytes)\n", cookiesExists, cookiesSize)
	fmt.Printf("Login Data File Exists:            %t\n", loginDataExists)
	fmt.Printf("Cookie count before startup:       N/A (database encrypted on disk)\n")
	fmt.Printf("Cookie count after launch:         %d\n", len(cookiesBeforeNav))
	fmt.Printf("Current URL after startup:         %s\n", startupURL)
	fmt.Printf("Detected li_at cookie at startup:  %t\n", hasLiAtBefore)
	fmt.Printf("Detected JSESSIONID at startup:    %t\n", hasJSessionBefore)
	fmt.Println("====================================================")

	if sm.debug {
		fmt.Println("Browser Session Validation Debug Mode Active. Keeping browser open for 15 seconds...")
		time.Sleep(15 * time.Second)

		currURL, _ := b.CurrentURL()
		var title string
		_ = b.Evaluate("document.title", &title)

		cookies, _ := b.Cookies()
		hasLiAt := false
		hasJSession := false
		for _, c := range cookies {
			if c.Name == "li_at" {
				hasLiAt = true
			}
			if c.Name == "JSESSIONID" {
				hasJSession = true
			}
		}

		fmt.Println("----------------------------------------")
		fmt.Println("Browser Session Validation Debug Info:")
		fmt.Printf("Current URL:       %s\n", currURL)
		fmt.Printf("Window Title:      %s\n", title)
		fmt.Printf("Cookies Count:     %d\n", len(cookies))
		fmt.Printf("li_at Cookie:      %t\n", hasLiAt)
		fmt.Printf("JSESSIONID Cookie: %t\n", hasJSession)
		fmt.Println("----------------------------------------")

		// Create directory
		_ = os.MkdirAll(".discovery/debug", 0755)

		// Screenshot
		buf, err := b.Screenshot()
		if err == nil {
			_ = os.WriteFile(".discovery/debug/session.png", buf, 0644)
		} else {
			fmt.Printf("Failed to capture debug screenshot: %v\n", err)
		}

		// HTML
		html, err := b.HTML()
		if err == nil {
			_ = os.WriteFile(".discovery/debug/session.html", []byte(html), 0644)
		} else {
			fmt.Printf("Failed to capture debug HTML: %v\n", err)
		}
	}

	const feedURL = "https://www.linkedin.com/feed/"

	startTime := time.Now()
	if err := b.Navigate(feedURL); err != nil {
		return fmt.Errorf("linkedin session: failed to navigate to feed: %w", err)
	}
	navDuration := time.Since(startTime)

	currentURL, err := b.CurrentURL()
	if err != nil {
		return fmt.Errorf("linkedin session: failed to get current URL: %w", err)
	}

	// Detect name of authenticated user if possible (best-effort)
	var authenticatedUser string
	_ = b.Evaluate(`
		(function() {
			var el = document.querySelector('.global-nav__me-photo') ||
			         document.querySelector('[data-control-name="identity_welcome_message"]');
			return el ? (el.alt || el.innerText || '') : '';
		})()
	`, &authenticatedUser)
	authenticatedUser = strings.TrimSpace(authenticatedUser)

	// Get page title for logging
	var pageTitle string
	_ = b.Evaluate("document.title", &pageTitle)

	fmt.Println("----------------------------------------")
	fmt.Println("LinkedIn Navigation Verification:")
	fmt.Printf("Current URL:         %s\n", currentURL)
	fmt.Printf("Page Title:          %s\n", pageTitle)
	fmt.Printf("Navigation Duration: %s\n", navDuration)
	fmt.Println("----------------------------------------")

	// Determine validity
	isValid := strings.Contains(currentURL, "/feed")
	isExpired := strings.Contains(currentURL, "/uas/login") ||
		strings.Contains(currentURL, "/login") ||
		strings.Contains(currentURL, "/checkpoint") ||
		strings.Contains(currentURL, "/challenge") ||
		strings.Contains(currentURL, "authwall")

	// Get cookies again to check if li_at exists after navigation
	cookiesAfterNav, _ := b.Cookies()
	var hasLiAtAfter bool
	for _, c := range cookiesAfterNav {
		if c.Name == "li_at" {
			hasLiAtAfter = true
			break
		}
	}

	fmt.Println("====================================================")
	fmt.Printf("LinkedIn Redirected to Login:      %t\n", isExpired)
	fmt.Printf("Detected li_at Cookie:             %t\n", hasLiAtAfter)
	fmt.Println("====================================================")

	// Print validation report
	sm.printReport(profileDir, userDataDir, currentURL, pageTitle, authenticatedUser, isValid)

	if isExpired {
		return fmt.Errorf("LinkedIn authentication error: Session expired or redirected to auth/challenge. Current URL: %s", currentURL)
	}

	if !isValid {
		var failureReason string
		if !cookiesExists {
			failureReason = fmt.Sprintf("cookies database missing on disk (checked under %s)", filepath.Join(userDataDir, profileDir))
		} else if !hasLiAtAfter {
			failureReason = "no li_at cookie found in browser session after navigating to feed"
		} else {
			failureReason = fmt.Sprintf("unexpected URL or DOM state (Current URL: %s)", currentURL)
		}

		// Dump raw HTML to debug/session.html for inspection
		_ = os.MkdirAll("debug", 0755)
		html, _ := b.HTML()
		_ = os.WriteFile("debug/session.html", []byte(html), 0644)

		return fmt.Errorf("LinkedIn session invalid: %s\nHTML snapshot saved to debug/session.html", failureReason)
	}

	fmt.Println("LinkedIn session validated successfully.")

	return nil
}

func (sm *SessionManager) printReport(profileDir, userDataDir, currentURL, pageTitle, authenticatedUser string, valid bool) {
	fmt.Println("LinkedIn Session Validation Summary:")
	fmt.Println()

	if userDataDir != "" {
		fmt.Printf("User Data Directory:\n%s\n\n", userDataDir)
	}
	if profileDir != "" {
		fmt.Printf("Browser Profile:\n%s\n\n", profileDir)
	}
	fmt.Printf("Current URL:\n%s\n\n", currentURL)
	if pageTitle != "" {
		fmt.Printf("Page Title:\n%s\n\n", pageTitle)
	}
	if authenticatedUser != "" {
		fmt.Printf("Authenticated User:\n%s\n\n", authenticatedUser)
	}

	fmt.Println("LinkedIn Session:")
	if valid {
		fmt.Println("VALID")
	} else {
		fmt.Println("INVALID")
	}
	fmt.Println()
}
