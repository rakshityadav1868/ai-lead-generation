package discovery

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
)

type BrowserManager struct {
	cfg            Config
	logger         *slog.Logger
	browser        browser.Browser
	sessionManager *session.SessionManager
}

func NewBrowserManager(cfg Config, logger *slog.Logger) *BrowserManager {
	if logger == nil {
		logger = slog.Default()
	}
	sm := session.NewSessionManager(cfg.ChromeProfile, cfg.DebugBrowser)
	return &BrowserManager{
		cfg:            cfg,
		logger:         logger,
		sessionManager: sm,
	}
}

func (bm *BrowserManager) Browser() browser.Browser {
	return bm.browser
}

func (bm *BrowserManager) Launch(ctx context.Context) error {
	bm.logger.Info("[DISCOVERY] Launching browser...", "engine", bm.cfg.BrowserEngine, "headless", bm.cfg.Headless)
	
	var b browser.Browser
	var err error

	engine := strings.ToLower(strings.TrimSpace(bm.cfg.BrowserEngine))
	switch engine {
	case "firefox":
		liAt := os.Getenv("LINKEDIN_LI_AT")
		b, err = browser.NewFirefoxBrowser(bm.cfg.Headless, liAt, bm.cfg.FirefoxProfile)
	case "chrome", "":
		b, err = browser.NewChromedpBrowser(bm.cfg.Headless, bm.cfg.ChromeProfile)
	default:
		return fmt.Errorf("unsupported browser engine %q (use chrome | firefox)", engine)
	}

	if err != nil {
		return fmt.Errorf("failed to launch browser: %w", err)
	}

	bm.browser = b
	bm.logger.Info("[DISCOVERY] Browser launched successfully")
	return nil
}

func (bm *BrowserManager) Close() error {
	if bm.browser == nil {
		return nil
	}
	bm.logger.Info("[DISCOVERY] Closing browser...")
	err := bm.browser.Close()
	bm.browser = nil
	return err
}

func (bm *BrowserManager) Restart(ctx context.Context) error {
	bm.logger.Info("[DISCOVERY] Restarting browser...")
	_ = bm.Close()
	// Add a small cool-off before starting again to avoid lock collisions
	time.Sleep(2 * time.Second)
	return bm.Launch(ctx)
}

func (bm *BrowserManager) ValidateSession(ctx context.Context) error {
	if bm.browser == nil {
		return fmt.Errorf("cannot validate session: browser not launched")
	}
	if strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true" {
		return nil
	}
	return bm.sessionManager.Validate(bm.browser)
}

func (bm *BrowserManager) WaitForManualLogin(ctx context.Context) error {
	bm.logger.Warn("[DISCOVERY] LinkedIn login expired. Please log in manually in the browser window.")
	fmt.Println("\n[DISCOVERY] [ACTION REQUIRED] LinkedIn login expired/required. Please log in manually in the browser window.")
	fmt.Println("[DISCOVERY] The crawler is paused. Once you finish signing in and see the LinkedIn feed, the crawler will continue automatically.")

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
			bm.logger.Info("[DISCOVERY] Checking session validity...")
			if err := bm.ValidateSession(ctx); err == nil {
				bm.logger.Info("[DISCOVERY] Session successfully validated! Resuming discovery.")
				fmt.Println("[DISCOVERY] Session successfully validated! Resuming discovery...")
				return nil
			}
		}
	}
}
