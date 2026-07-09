package safety

import (
	"sync"
)

const (
	RiskSearch       = 3
	RiskCompanyVisit = 2
	RiskScroll       = 1
	RiskClick        = 2
	RiskInteraction  = 2
)

type RiskBudget struct {
	mu            sync.Mutex
	InitialBudget int
	Remaining     int
}

func NewRiskBudget(initial int) *RiskBudget {
	if initial <= 0 {
		initial = 100
	}
	return &RiskBudget{
		InitialBudget: initial,
		Remaining:     initial,
	}
}

func (r *RiskBudget) GetRemaining() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Remaining
}

func (r *RiskBudget) SetRemaining(val int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Remaining = val
}

func (r *RiskBudget) Consume(points int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Remaining < points {
		return false
	}
	r.Remaining -= points
	return true
}

func (r *RiskBudget) CanAfford(points int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Remaining >= points
}
