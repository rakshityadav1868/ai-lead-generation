package navigator

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type Navigator struct {
	browser browser.Browser
	cfg     types.SearchConfig
}

func New(b browser.Browser, cfg types.SearchConfig) *Navigator {
	if cfg.MinDelay <= 0 {
		cfg.MinDelay = 2
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = 5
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

		err := n.browser.Navigate(targetURL)
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(2 * time.Second) // basic backoff
	}
	return fmt.Errorf("navigator: failed to navigate after %d retries: %w", n.cfg.RetryCount, lastErr)
}

func (n *Navigator) GetHTML(ctx context.Context) (string, error) {
	return n.browser.HTML()
}

func (n *Navigator) WaitVisible(ctx context.Context, selector string) error {
	return n.browser.WaitVisible(selector)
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
	delta := n.cfg.MaxDelay - n.cfg.MinDelay
	var delaySec int
	if delta <= 0 {
		delaySec = n.cfg.MinDelay
	} else {
		delaySec = n.cfg.MinDelay + rand.Intn(delta+1)
	}

	timer := time.NewTimer(time.Duration(delaySec) * time.Second)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
