// Package health holds registered runtime dataset checks without depending on
// the server or on any dataset implementation.
package health

import "sync"

// Check describes one public-safe dataset health check.
type Check struct {
	Key      string
	Critical bool
	Status   func() string
}

// Registry stores checks in registration order.
type Registry struct {
	mu     sync.RWMutex
	checks []Check
	keys   map[string]struct{}
}

// NewRegistry returns an empty dataset health registry.
func NewRegistry() *Registry {
	return &Registry{keys: make(map[string]struct{})}
}

// Register adds a dataset check once. Duplicate keys and incomplete checks are
// ignored so callers can safely register during repeated initialization.
func (r *Registry) Register(key string, critical bool, status func() string) {
	if r == nil || key == "" || status == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keys == nil {
		r.keys = make(map[string]struct{})
	}
	if _, exists := r.keys[key]; exists {
		return
	}
	r.keys[key] = struct{}{}
	r.checks = append(r.checks, Check{Key: key, Critical: critical, Status: status})
}

// Checks returns a stable snapshot in registration order.
func (r *Registry) Checks() []Check {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Check(nil), r.checks...)
}
