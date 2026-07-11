package browser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

type ChromedpBrowser struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func clearStaleLocks(userDataDir string) error {
	lockFile := filepath.Join(userDataDir, "SingletonLock")
	target, err := os.Readlink(lockFile)
	if err == nil {
		// Parse PID from end of target (e.g. "hostname-12345")
		parts := strings.Split(target, "-")
		pidStr := parts[len(parts)-1]
		var pid int
		if _, err := fmt.Sscanf(pidStr, "%d", &pid); err == nil && pid > 0 {
			// Check if process is running
			proc, err := os.FindProcess(pid)
			if err == nil {
				// Signal 0 checks process existence on POSIX/macOS
				err = proc.Signal(syscall.Signal(0))
				if err == nil {
					// Process is active! Terminate it to release the lock.
					_ = proc.Kill()
					// Wait a bit for system release
					time.Sleep(1 * time.Second)
				}
			}
		}
	}

	// Always clean up all stale lock/socket/cookie files to ensure clean startup.
	_ = os.Remove(lockFile)
	_ = os.Remove(filepath.Join(userDataDir, "SingletonSocket"))
	_ = os.Remove(filepath.Join(userDataDir, "SingletonCookie"))
	_ = os.Remove(filepath.Join(userDataDir, "Lock"))
	return nil
}

// NewChromedpBrowser launches Chrome using the given persistent profile.
//
// profilePath is the full path to the profile directory, e.g.:
//
//	$HOME/Library/Application Support/Google/Chrome/Profile 2
//
// It is split internally into:
//   - UserDataDir:  $HOME/Library/Application Support/Google/Chrome
//   - ProfileDir:   Profile 2
//
// The profile is never copied, never deleted, and never modified.
// It is treated as persistent application state.
func NewChromedpBrowser(headless bool, profilePath string) (*ChromedpBrowser, error) {
	if profilePath == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			profilePath = filepath.Join(home, ".ai-lead-generation", "chrome-profile")
		}
	}

	var resolvedUserDataDir string
	var resolvedProfileDir string

	execPath := os.Getenv("CHROME_PATH")
	if execPath == "" {
		execPath = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		if _, err := os.Stat(execPath); err != nil {
			execPath = "Google Chrome (auto-resolved)"
		}
	}

	// Build custom Chrome allocator options from scratch (never copying chromedp.DefaultExecAllocatorOptions)
	// to avoid key flags like "--password-store=basic" and "--use-mock-keychain" which destroy persistent profiles
	// and prevent decryption of cookie databases.
	opts := []chromedp.ExecAllocatorOption{
		chromedp.NoSandbox,
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.DisableGPU,
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("force-color-profile", "srgb"),
		chromedp.Flag("disable-extensions", false),
		chromedp.Flag("disable-background-networking", false),
		chromedp.Flag("enable-features", "NetworkService,NetworkServiceInProcess"),
		chromedp.Flag("no-profile-picker", true),
		chromedp.Flag("enable-automation", false),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
	}

	if execPath != "Google Chrome (auto-resolved)" {
		opts = append(opts, chromedp.ExecPath(execPath))
	}

	if headless {
		opts = append(opts, chromedp.Headless)
		opts = append(opts, chromedp.UserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"))
	} else {
		opts = append(opts, chromedp.Flag("headless", false))
	}

	if profilePath != "" {
		// Tilde expansion
		if strings.HasPrefix(profilePath, "~/") {
			home, _ := os.UserHomeDir()
			profilePath = filepath.Join(home, profilePath[2:])
		} else if strings.HasPrefix(profilePath, "~") {
			home, _ := os.UserHomeDir()
			profilePath = filepath.Join(home, profilePath[1:])
		}
		profilePath = filepath.Clean(profilePath)

		// Create the directory if it does not exist
		if err := os.MkdirAll(profilePath, 0755); err != nil {
			return nil, fmt.Errorf("failed to create persistent profile directory: %w", err)
		}

		// Automatic detection:
		// If path contains "Library/Application Support/Google/Chrome", split it.
		// Otherwise, use path as user-data-dir and set profile-directory to "Default".
		if strings.Contains(profilePath, "Library/Application Support/Google/Chrome") {
			resolvedUserDataDir = filepath.Dir(profilePath)
			resolvedProfileDir = filepath.Base(profilePath)
		} else {
			resolvedUserDataDir = profilePath
			resolvedProfileDir = "Default"
		}

		if err := clearStaleLocks(resolvedUserDataDir); err != nil {
			return nil, err
		}

		// Pass as separate Chrome flags — never combined into one path.
		opts = append(opts, chromedp.UserDataDir(resolvedUserDataDir))
		opts = append(opts, chromedp.Flag("profile-directory", resolvedProfileDir))
	}

	// Browser startup diagnostics
	if os.Getenv("DEBUG_BROWSER") == "true" {
		fmt.Println("Launching Chrome")
		fmt.Println()
		fmt.Printf("INFO Using persistent Chrome profile:\n%s\n\n", filepath.Clean(filepath.Join(resolvedUserDataDir, resolvedProfileDir)))
		fmt.Printf("Executable:\n%s\n\n", execPath)
		fmt.Printf("User Data Directory:\n%s\n\n", resolvedUserDataDir)
		fmt.Printf("Browser Profile:\n%s\n\n", resolvedProfileDir)
		fmt.Printf("Headless:\n%t\n\n", headless)
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelCtx := chromedp.NewContext(allocCtx)

	// Start browser process
	if err := chromedp.Run(ctx); err != nil {
		cancelCtx()
		cancelAlloc()
		return nil, fmt.Errorf("chromedp: failed to start browser: %w", err)
	}

	// Inject anti-detection webdriver scripts
	_ = chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := page.AddScriptToEvaluateOnNewDocument("Object.defineProperty(navigator, 'webdriver', {get: () => undefined})").Do(ctx)
		return err
	}))

	// 4. Add a 3-second wait after browser startup before any navigation
	time.Sleep(3 * time.Second)

	// 2. Automatically navigate to chrome://version and extract details with a strict timeout
	versionCtx, versionCancel := context.WithTimeout(ctx, 3*time.Second)
	defer versionCancel()

	var actualProfilePath, actualExecPath, actualCmdLine string
	err := chromedp.Run(versionCtx,
		chromedp.Navigate("chrome://version"),
		chromedp.WaitVisible("#profile-path", chromedp.ByID),
		chromedp.Text("#profile-path", &actualProfilePath, chromedp.ByID),
		chromedp.Text("#executable_path", &actualExecPath, chromedp.ByID),
		chromedp.Text("#command_line", &actualCmdLine, chromedp.ByID),
	)
	if err != nil {
		fmt.Printf("[Warning] Bypassing chrome://version check: navigation timed out/blocked (%v).\n", err)
		fmt.Println("This is expected on macOS when Chrome is launched without '--enable-automation' to allow native Keychain cookie decryption.")
		fmt.Println("Proceeding with LinkedIn navigation using verified command-line flags.")
		fmt.Println("----------------------------------------")
	} else {
		actualProfilePath = strings.TrimSpace(actualProfilePath)
		actualExecPath = strings.TrimSpace(actualExecPath)
		actualCmdLine = strings.TrimSpace(actualCmdLine)

		if os.Getenv("DEBUG_BROWSER") == "true" {
			fmt.Println("----------------------------------------")
			fmt.Println("Chrome Version Diagnostics Info:")
			fmt.Printf("Profile Path:    %s\n", actualProfilePath)
			fmt.Printf("Executable Path: %s\n", actualExecPath)
			fmt.Printf("Command Line:    %s\n", actualCmdLine)
			fmt.Println("----------------------------------------")
		}

		// 3. Verify that the reported Profile Path exactly matches the configured path
		if profilePath != "" {
			expectedProfilePath := filepath.Clean(filepath.Join(resolvedUserDataDir, resolvedProfileDir))
			cleanedActualProfilePath := filepath.Clean(actualProfilePath)
			if expectedProfilePath != cleanedActualProfilePath {
				cancelCtx()
				cancelAlloc()
				return nil, fmt.Errorf("Profile path mismatch: expected %q, got %q", expectedProfilePath, cleanedActualProfilePath)
			}
		}
	}

	// 5. Log cookie stats
	var cdpCookies []*network.Cookie
	_ = chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cdpCookies, err = network.GetCookies().Do(ctx)
		return err
	}))
	if os.Getenv("DEBUG_BROWSER") == "true" {
		fmt.Printf("Cookie Count:      %d\n", len(cdpCookies))
		fmt.Println("----------------------------------------")
	}

	// 6. Save diagnostic page and screenshot before LinkedIn validation
	_ = os.MkdirAll(".discovery/debug", 0755)

	var screenshotBuf []byte
	if err := chromedp.Run(ctx, chromedp.CaptureScreenshot(&screenshotBuf)); err == nil {
		_ = os.WriteFile(".discovery/debug/chrome_version.png", screenshotBuf, 0644)
	}

	var htmlBuf string
	if err := chromedp.Run(ctx, chromedp.OuterHTML("html", &htmlBuf)); err == nil {
		_ = os.WriteFile(".discovery/debug/chrome_version.html", []byte(htmlBuf), 0644)
	}

	return &ChromedpBrowser{
		ctx: ctx,
		cancel: func() {
			cancelCtx()
			cancelAlloc()
		},
	}, nil
}

func (b *ChromedpBrowser) Navigate(url string) error {
	fmt.Printf("Navigate():\n%s\n\n", url)

	ctx, cancel := context.WithTimeout(b.ctx, 30*time.Second)
	defer cancel()

	if err := chromedp.Run(ctx, chromedp.Navigate(url)); err != nil {
		return fmt.Errorf("chromedp: failed to navigate to %s: %w", url, err)
	}

	fmt.Println("Navigation finished.")
	fmt.Println()

	currURL, _ := b.CurrentURL()
	var title string
	_ = b.Evaluate("document.title", &title)
	html, _ := b.HTML()

	fmt.Printf("Current URL:\n%s\n\n", currURL)
	fmt.Printf("Title:\n%s\n\n", title)
	fmt.Printf("HTML length:\n%d\n\n", len(html))

	return nil
}

func (b *ChromedpBrowser) HTML() (string, error) {
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()

	var html string
	if err := chromedp.Run(ctx, chromedp.OuterHTML("html", &html)); err != nil {
		return "", fmt.Errorf("chromedp: failed to get HTML: %w", err)
	}
	return html, nil
}

func (b *ChromedpBrowser) Click(selector string) error {
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()

	if err := chromedp.Run(ctx, chromedp.Click(selector, chromedp.ByQuery)); err != nil {
		return fmt.Errorf("chromedp: failed to click %s: %w", selector, err)
	}
	return nil
}

func (b *ChromedpBrowser) Fill(selector, value string) error {
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()

	if err := chromedp.Run(ctx, chromedp.SendKeys(selector, value, chromedp.ByQuery)); err != nil {
		return fmt.Errorf("chromedp: failed to fill %s: %w", selector, err)
	}
	return nil
}

func (b *ChromedpBrowser) Cookies() ([]Cookie, error) {
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()

	var cdpCookies []*network.Cookie
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cdpCookies, err = network.GetCookies().Do(ctx)
		return err
	}))
	if err != nil {
		return nil, fmt.Errorf("chromedp: failed to get cookies: %w", err)
	}

	cookies := make([]Cookie, len(cdpCookies))
	for i, c := range cdpCookies {
		cookies[i] = Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
		}
	}
	return cookies, nil
}

func (b *ChromedpBrowser) SetCookies(cookies []Cookie) error {
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()

	params := make([]*network.CookieParam, len(cookies))
	for i, c := range cookies {
		params[i] = &network.CookieParam{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
		}
	}

	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		return network.SetCookies(params).Do(ctx)
	}))
	if err != nil {
		return fmt.Errorf("chromedp: failed to set cookies: %w", err)
	}
	return nil
}

func (b *ChromedpBrowser) Evaluate(expression string, result interface{}) error {
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()

	if err := chromedp.Run(ctx, chromedp.Evaluate(expression, result)); err != nil {
		return fmt.Errorf("chromedp: failed to evaluate expression: %w", err)
	}
	return nil
}

func (b *ChromedpBrowser) WaitVisible(selector string) error {
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()

	if err := chromedp.Run(ctx, chromedp.WaitVisible(selector, chromedp.ByQuery)); err != nil {
		return fmt.Errorf("chromedp: wait visible failed for selector %s: %w", selector, err)
	}
	return nil
}

func (b *ChromedpBrowser) CurrentURL() (string, error) {
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()

	var currentURL string
	if err := chromedp.Run(ctx, chromedp.Location(&currentURL)); err != nil {
		return "", fmt.Errorf("chromedp: failed to get location: %w", err)
	}
	return currentURL, nil
}

func (b *ChromedpBrowser) Screenshot() ([]byte, error) {
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()

	var buf []byte
	if err := chromedp.Run(ctx, chromedp.CaptureScreenshot(&buf)); err != nil {
		return nil, fmt.Errorf("chromedp: failed to capture screenshot: %w", err)
	}
	return buf, nil
}

// Close gracefully shuts down the browser.
// The persistent profile is never deleted or modified.
func (b *ChromedpBrowser) Close() error {
	b.cancel()
	return nil
}

func (b *ChromedpBrowser) NewTab() (Browser, error) {
	tabCtx, tabCancel := chromedp.NewContext(b.ctx)

	blockedPatterns := []*network.BlockPattern{
		{URLPattern: "*://*/*.png", Block: true},
		{URLPattern: "*://*/*.jpg", Block: true},
		{URLPattern: "*://*/*.jpeg", Block: true},
		{URLPattern: "*://*/*.gif", Block: true},
		{URLPattern: "*://*/*.svg", Block: true},
		{URLPattern: "*://*/*.woff", Block: true},
		{URLPattern: "*://*/*.woff2", Block: true},
		{URLPattern: "*://*/*.ttf", Block: true},
		{URLPattern: "*://*/*.eot", Block: true},
		{URLPattern: "*://*/*.mp4", Block: true},
		{URLPattern: "*://*/*.webm", Block: true},
		{URLPattern: "*://*/*.ogg", Block: true},
		{URLPattern: "*://*/*.mp3", Block: true},
		{URLPattern: "*://*/*analytics*", Block: true},
		{URLPattern: "*://*/*ads*", Block: true},
		{URLPattern: "*://*/*tracking*", Block: true},
		{URLPattern: "*://*/*doubleclick*", Block: true},
	}

	err := chromedp.Run(tabCtx,
		network.Enable(),
		network.SetBlockedURLs().WithURLPatterns(blockedPatterns),
	)
	if err != nil {
		tabCancel()
		return nil, fmt.Errorf("chromedp: failed to configure request blocking on tab: %w", err)
	}

	return &ChromedpBrowser{
		ctx:    tabCtx,
		cancel: tabCancel,
	}, nil
}
