package discovery

import (
	"context"
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

type TabPool struct {
	master browser.Browser
	tabs   []browser.Browser
}

func NewTabPool(master browser.Browser, size int) *TabPool {
	return &TabPool{
		master: master,
	}
}

func (p *TabPool) Initialize(ctx context.Context) error {
	// Initialize exactly 3 persistent tabs
	p.tabs = make([]browser.Browser, 3)
	for i := 0; i < 3; i++ {
		t, err := p.master.NewTab()
		if err != nil {
			// clean up previously created tabs on failure
			for _, prev := range p.tabs {
				if prev != nil {
					_ = prev.Close()
				}
			}
			return fmt.Errorf("failed to create persistent tab %d: %w", i, err)
		}
		p.tabs[i] = t
	}
	return nil
}

func (p *TabPool) GetTab(index int) browser.Browser {
	if index < 0 || index >= len(p.tabs) {
		return nil
	}
	return p.tabs[index]
}

func (p *TabPool) Close() error {
	for _, t := range p.tabs {
		if t != nil {
			_ = t.Close()
		}
	}
	p.tabs = nil
	return nil
}

// Acquire is a compatibility stub returning the first persistent tab
func (p *TabPool) Acquire(ctx context.Context) (browser.Browser, error) {
	if len(p.tabs) > 0 {
		return p.tabs[0], nil
	}
	return p.master.NewTab()
}

// Release is a compatibility stub
func (p *TabPool) Release(tab browser.Browser) {}
