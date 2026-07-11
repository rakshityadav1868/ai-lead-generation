package provider

import (
	"errors"
	"sync"
)

// ErrUnsupported is returned by Provider.Fetch when the provider does not serve
// the requested capability. The orchestrator never sends a provider a capability
// it did not register for, so this is a defensive guard, not a routing path.
var ErrUnsupported = errors.New("provider: capability not supported")

// Registry indexes registered providers by capability so routing is O(1) and
// vendor-agnostic. It is safe for concurrent use.
type Registry struct {
	mu       sync.RWMutex
	all      []Provider
	byCap    map[Capability][]Provider
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byCap: make(map[Capability][]Provider)}
}

// Register adds a provider, indexing it under every capability it declares.
// Registration order is preserved, so callers can express priority (cheapest /
// freshest first) simply by registering in that order.
func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.all = append(r.all, p)
	for _, c := range p.Capabilities() {
		r.byCap[c] = append(r.byCap[c], p)
	}
}

// Providers returns every provider that serves capability c, in registration
// (priority) order.
func (r *Registry) Providers(c Capability) []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byCap[c]
	out := make([]Provider, len(src))
	copy(out, src)
	return out
}

// Capabilities returns the union of all capabilities any registered provider can
// serve — the layer's total reach, which the planner can inspect.
func (r *Registry) Capabilities() []Capability {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Capability, 0, len(r.byCap))
	for c := range r.byCap {
		out = append(out, c)
	}
	return out
}

// All returns every registered provider.
func (r *Registry) All() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Provider, len(r.all))
	copy(out, r.all)
	return out
}
