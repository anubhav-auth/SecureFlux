package strategy

import (
	"fmt"
	"sync"
)

var (
	registryMu sync.RWMutex
	registry   = make(map[string]DependencyStrategy)
)

func init() {
	Register(&TopologicalSortStrategy{})
	Register(&AlphabeticalStrategy{})
	Register(&NoOrderStrategy{})
	Register(&ParallelStrategy{})
	// Explicit is registered dynamically or treated specially usually,
	// but we can register a default empty one if needed. 
	// The Orchestrator will likely instantiate Explicit manually if config is present.
}

func Register(s DependencyStrategy) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[s.Name()] = s
}

func Get(name string) (DependencyStrategy, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	
	if s, ok := registry[name]; ok {
		return s, nil
	}
	return nil, fmt.Errorf("strategy '%s' not found", name)
}