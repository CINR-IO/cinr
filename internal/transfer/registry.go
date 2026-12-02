package transfer

import (
	"fmt"
	"sync"
)

type Registry struct {
	mu      sync.RWMutex
	drivers map[string]Driver
}

func NewRegistry() *Registry { return &Registry{drivers: make(map[string]Driver)} }
func (r *Registry) Register(name string, d Driver) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" || d == nil {
		return fmt.Errorf("invalid driver")
	}
	if _, ok := r.drivers[name]; ok {
		return fmt.Errorf("duplicate driver %s", name)
	}
	r.drivers[name] = d
	return nil
}
func (r *Registry) Get(name string) (Driver, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.drivers[name]
	return d, ok
}
func (r *Registry) Disable(name string) { r.mu.Lock(); defer r.mu.Unlock(); delete(r.drivers, name) }
