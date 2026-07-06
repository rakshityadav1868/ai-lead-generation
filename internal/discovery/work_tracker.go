package discovery

import (
	"sync"
)

type WorkTracker struct {
	mu    sync.Mutex
	count int
	cond  *sync.Cond
}

func NewWorkTracker() *WorkTracker {
	wt := &WorkTracker{}
	wt.cond = sync.NewCond(&wt.mu)
	return wt
}

func (wt *WorkTracker) Add(n int) {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	wt.count += n
	if wt.count < 0 {
		wt.count = 0
	}
}

func (wt *WorkTracker) Done() {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	wt.count--
	if wt.count <= 0 {
		wt.count = 0
		wt.cond.Broadcast()
	}
}

func (wt *WorkTracker) Wait() {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	for wt.count > 0 {
		wt.cond.Wait()
	}
}

func (wt *WorkTracker) ActiveCount() int {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.count
}
