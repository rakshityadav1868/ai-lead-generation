package navigator

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

var (
	RecordNavigation func(time.Duration)
	RecordWaiting    func(time.Duration)
)

type Navigator struct {
	browser browser.Browser
	cfg     types.SearchConfig
}

func New(b browser.Browser, cfg types.SearchConfig) *Navigator {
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
	}
}

func (n *Navigator) Browser() browser.Browser {
	return n.browser
}

func (n *Navigator) Navigate(ctx context.Context, targetURL string) error {
	var lastErr error
	for i := 0; i < n.cfg.RetryCount; i++ {
		// Wait human-like delay before navigating
		n.Delay(ctx)

		start := time.Now()
		err := n.browser.Navigate(targetURL)
		if RecordNavigation != nil {
			RecordNavigation(time.Since(start))
		}
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(100 * time.Millisecond) // basic backoff scaled down from 2s
	}
	return fmt.Errorf("navigator: failed to navigate after %d retries: %w", n.cfg.RetryCount, lastErr)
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
	n.Delay(ctx)
	return n.browser.Click(selector)
}

func (n *Navigator) ScrollToBottom(ctx context.Context, count int) error {
	if count <= 0 {
		count = n.cfg.ScrollCount
	}
	for i := 0; i < count; i++ {
		n.Delay(ctx)
		var scrollHeight int
		// Scroll down
		err := n.browser.Evaluate("window.scrollTo(0, document.body.scrollHeight)", &scrollHeight)
		if err != nil {
			// ignore or log evaluate errors during scroll
		}
	}
	return nil
}

func (n *Navigator) Delay(ctx context.Context) {
	if os.Getenv("MOCK_LINKEDIN") == "true" {
		return
	}

	// Scale down delay from 2s-5s to 200ms-500ms
	delta := n.cfg.MaxDelay - n.cfg.MinDelay
	var delayMs int
	if delta <= 0 {
		delayMs = n.cfg.MinDelay * 100
	} else {
		delayMs = n.cfg.MinDelay*100 + rand.Intn(delta*100+1)
	}

	timer := time.NewTimer(time.Duration(delayMs) * time.Millisecond)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
