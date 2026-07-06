package discovery

import (
	"context"
	"fmt"
	"sync"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

type PoolTab struct {
	browser.Browser
	pool *TabPool
}

func (t *PoolTab) Close() error {
	err := t.Browser.Close()
	t.pool.release()
	return err
}

type TabPool struct {
	master browser.Browser
	sem    chan struct{}
	mu     sync.Mutex
	closed bool
}

func NewTabPool(master browser.Browser, maxConcurrent int) *TabPool {
	if maxConcurrent <= 0 {
		maxConcurrent = 24
	}
	return &TabPool{
		master: master,
		sem:    make(chan struct{}, maxConcurrent),
	}
}

func (p *TabPool) NewTab(ctx context.Context) (browser.Browser, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case p.sem <- struct{}{}:
	}

	p.mu.Lock()
	if p.closed {
		<-p.sem
		p.mu.Unlock()
		return nil, fmt.Errorf("tab pool: closed")
	}
	p.mu.Unlock()

	tab, err := p.master.NewTab()
	if err != nil {
		<-p.sem
		return nil, err
	}

	return &PoolTab{
		Browser: tab,
		pool:    p,
	}, nil
}

func (p *TabPool) release() {
	<-p.sem
}

func (p *TabPool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return nil
}
