package discovery

import (
	"context"
	"fmt"
	"sync"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

type TabPool struct {
	master browser.Browser
	tabs   chan browser.Browser
	mu     sync.Mutex
	closed bool
	size   int
}

func NewTabPool(master browser.Browser, size int) *TabPool {
	if size <= 0 {
		size = 24
	}
	return &TabPool{
		master: master,
		tabs:   make(chan browser.Browser, size),
		size:   size,
	}
}

func (p *TabPool) Initialize(ctx context.Context) error {
	for i := 0; i < p.size; i++ {
		tab, err := p.master.NewTab()
		if err != nil {
			// Clean up opened tabs on failure
			p.Close()
			return fmt.Errorf("tab pool: failed to pre-create tab %d: %w", i+1, err)
		}
		p.tabs <- tab
	}
	return nil
}

func (p *TabPool) Acquire(ctx context.Context) (browser.Browser, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case tab, ok := <-p.tabs:
		if !ok {
			return nil, fmt.Errorf("tab pool is closed")
		}
		return tab, nil
	}
}

func (p *TabPool) Release(tab browser.Browser) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		tab.Close()
		return
	}
	p.tabs <- tab
}

func (p *TabPool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	close(p.tabs)
	for tab := range p.tabs {
		tab.Close()
	}
	return nil
}
