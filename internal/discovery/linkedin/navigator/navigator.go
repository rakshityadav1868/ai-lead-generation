package navigator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/safety"
)

var (
	RecordNavigation func(time.Duration)
	RecordWaiting    func(time.Duration)

	AcquireToken func(ctx context.Context, targetURL string) error
	ReleaseToken func(targetURL string)
	ReportResult func(targetURL string, duration time.Duration, err error, html string)
)

// ReportBlocked is a no-op or simple logging hook in the simplified engine.
func ReportBlocked(targetURL, blockKind, html string) {
	fmt.Printf("[Warning] Blocked page (%s) detected at: %s\n", blockKind, targetURL)
}

type Navigator struct {
	browser browser.Browser
	cfg     types.SearchConfig
	safety  *safety.SafetyScheduler
}

func New(b browser.Browser, cfg types.SearchConfig, s *safety.SafetyScheduler) *Navigator {
	if cfg.MinDelay <= 0 {
		cfg.MinDelay = 500
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = 1500
	}
	if cfg.RetryCount <= 0 {
		cfg.RetryCount = 3
	}
	return &Navigator{
		browser: b,
		cfg:     cfg,
		safety:  s,
	}
}

func (n *Navigator) Browser() browser.Browser {
	return n.browser
}

func (n *Navigator) Navigate(ctx context.Context, targetURL string) error {
	action := safety.ActionProfileVisit
	if strings.Contains(targetURL, "/search/") {
		action = safety.ActionSearch
	}

	locked, err := n.safety.BeforeAction(ctx, action, targetURL)
	if err != nil {
		return err
	}

	navStart := time.Now()
	err = n.browser.Navigate(targetURL)
	navDuration := time.Since(navStart)

	if RecordNavigation != nil {
		RecordNavigation(navDuration)
	}

	currURL, _ := n.browser.CurrentURL()
	html, _ := n.browser.HTML()

	statusCode := 200
	if err != nil {
		statusCode = 500
	} else if strings.Contains(currURL, "uas/login") || strings.Contains(currURL, "uas/challenge") || strings.Contains(currURL, "checkpoint") {
		statusCode = 302
	}

	afterErr := n.safety.AfterAction(ctx, safety.EventType(action), currURL, statusCode, html, err, locked)
	if afterErr != nil {
		return afterErr
	}

	if err != nil {
		// Retry once on failure
		lockedRetry, retryErr := n.safety.BeforeAction(ctx, action, targetURL)
		if retryErr != nil {
			return retryErr
		}
		err = n.browser.Navigate(targetURL)
		currURL, _ = n.browser.CurrentURL()
		html, _ = n.browser.HTML()
		if err == nil {
			statusCode = 200
		} else {
			statusCode = 500
		}
		_ = n.safety.AfterAction(ctx, safety.EventType(action), currURL, statusCode, html, err, lockedRetry)
	}

	if err != nil {
		return fmt.Errorf("navigator: failed to navigate after 1 retry: %w", err)
	}

	return nil
}

func (n *Navigator) GetHTML(ctx context.Context) (string, error) {
	return n.browser.HTML()
}

func (n *Navigator) WaitVisible(ctx context.Context, selector string) error {
	start := time.Now()
	err := n.browser.WaitVisible(selector)
	if RecordWaiting != nil {
		RecordWaiting(time.Since(start))
	}
	return err
}

func (n *Navigator) CurrentURL(ctx context.Context) (string, error) {
	return n.browser.CurrentURL()
}

func (n *Navigator) Click(ctx context.Context, selector string) error {
	locked, err := n.safety.BeforeAction(ctx, safety.ActionClick, selector)
	if err != nil {
		return err
	}
	err = n.browser.Click(selector)
	_ = n.safety.AfterAction(ctx, safety.EventClick, selector, 200, "", err, locked)
	return err
}

func (n *Navigator) ScrollToBottom(ctx context.Context, count int) error {
	locked, err := n.safety.BeforeAction(ctx, safety.ActionScroll, "")
	if err != nil {
		return err
	}
	err = n.safety.HumanScroll(ctx, n.browser, count)
	_ = n.safety.AfterAction(ctx, safety.EventScroll, "", 200, "", err, locked)
	return err
}

func (n *Navigator) Delay(ctx context.Context) {
	// No-op. Delays are now managed adaptively by the safety layer in BeforeAction.
}
