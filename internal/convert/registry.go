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
	Register(NewAutoStrategy())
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
	if name == "" {
		// Return default auto strategy
		if s, ok := registry["auto"]; ok {
			return s, nil
		}
	}
	return nil, fmt.Errorf("type mapping strategy '%s' not found", name)
}
