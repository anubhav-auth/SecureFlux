// internal/convert/registry.go
package convert

import (
	"fmt"
	"sync"
)

var (
	mu       sync.RWMutex
	registry = make(map[string]TypeMappingStrategy)
)

func init() {
	// Register default strategies
	Register(&AutoStrategy{})
	Register(&StrictStrategy{})
	Register(&PermissiveStrategy{})
}

func Register(s TypeMappingStrategy) {
	mu.Lock()
	defer mu.Unlock()
	registry[s.Name()] = s
}

func Get(name string) (TypeMappingStrategy, error) {
	mu.RLock()
	defer mu.RUnlock()
	
	if s, ok := registry[name]; ok {
		return s, nil
	}
	// Default to Auto if not found or empty
	if name == "" {
		return registry["auto"], nil
	}
	return nil, fmt.Errorf("type mapping strategy '%s' not found", name)
}