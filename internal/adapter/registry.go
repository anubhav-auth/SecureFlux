// internal/adapter/registry.go
package adapter

import (
	"fmt"
	"strings"
	"sync"
)

// Factory definitions for instantiating adapters.
type SourceAdapterFactory func(config AdapterConfig) (SourceAdapter, error)
type DestinationAdapterFactory func(config AdapterConfig) (DestinationAdapter, error)

// AdapterInfo describes a registered adapter for CLI listing.
type AdapterInfo struct {
	Scheme      string
	Name        string
	Description string
	Roles       []string // e.g. "source", "destination"
	
	// Capabilities metadata
	SourceCaps *SourceCapabilities
	DestCaps   *DestinationCapabilities
}

// Registry manages the lifecycle and discovery of database adapters.
type Registry struct {
	mu           sync.RWMutex
	sources      map[string]SourceAdapterFactory
	destinations map[string]DestinationAdapterFactory
	infos        map[string]AdapterInfo
}

// globalRegistry is the singleton instance used by the application.
var (
	globalRegistry = &Registry{
		sources:      make(map[string]SourceAdapterFactory),
		destinations: make(map[string]DestinationAdapterFactory),
		infos:        make(map[string]AdapterInfo),
	}
)

// RegisterSource adds a source adapter factory to the registry.
func RegisterSource(scheme, name string, caps SourceCapabilities, factory SourceAdapterFactory) {
	globalRegistry.mu.Lock()
	defer globalRegistry.mu.Unlock()

	globalRegistry.sources[scheme] = factory
	updateInfo(scheme, name, "source", &caps, nil)
}

// RegisterDestination adds a destination adapter factory to the registry.
func RegisterDestination(scheme, name string, caps DestinationCapabilities, factory DestinationAdapterFactory) {
	globalRegistry.mu.Lock()
	defer globalRegistry.mu.Unlock()

	globalRegistry.destinations[scheme] = factory
	updateInfo(scheme, name, "destination", nil, &caps)
}

// updateInfo updates the metadata for an adapter scheme.
func updateInfo(scheme, name, role string, srcCaps *SourceCapabilities, destCaps *DestinationCapabilities) {
	info, exists := globalRegistry.infos[scheme]
	if !exists {
		info = AdapterInfo{
			Scheme: scheme,
			Name:   name,
			Roles:  []string{},
		}
	}
	
	// Add role if not present
	roleExists := false
	for _, r := range info.Roles {
		if r == role {
			roleExists = true
			break
		}
	}
	if !roleExists {
		info.Roles = append(info.Roles, role)
	}
	
	if srcCaps != nil {
		info.SourceCaps = srcCaps
	}
	if destCaps != nil {
		info.DestCaps = destCaps
	}
	
	globalRegistry.infos[scheme] = info
}

// GetSource instantiates a source adapter based on the DSN scheme.
func GetSource(dsn string, options map[string]string) (SourceAdapter, error) {
	scheme, err := ParseScheme(dsn)
	if err != nil {
		return nil, err
	}

	globalRegistry.mu.RLock()
	factory, ok := globalRegistry.sources[scheme]
	globalRegistry.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("no source adapter found for scheme '%s'", scheme)
	}

	// Create generic config object
	cfg := AdapterConfig{
		DSN:     dsn,
		Options: options,
	}
    
    if cfg.Options == nil {
        cfg.Options = make(map[string]string)
    }

	return factory(cfg)
}

// GetDestination instantiates a destination adapter based on the DSN scheme.
func GetDestination(dsn string, options map[string]string) (DestinationAdapter, error) {
	scheme, err := ParseScheme(dsn)
	if err != nil {
		return nil, err
	}

	globalRegistry.mu.RLock()
	factory, ok := globalRegistry.destinations[scheme]
	globalRegistry.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("no destination adapter found for scheme '%s'", scheme)
	}

	cfg := AdapterConfig{
		DSN:     dsn,
		Options: options,
	}
    
    if cfg.Options == nil {
        cfg.Options = make(map[string]string)
    }

	return factory(cfg)
}

// ListAdapters returns metadata for all registered adapters.
func ListAdapters() []AdapterInfo {
	globalRegistry.mu.RLock()
	defer globalRegistry.mu.RUnlock()

	list := make([]AdapterInfo, 0, len(globalRegistry.infos))
	for _, info := range globalRegistry.infos {
		list = append(list, info)
	}
	return list
}

// GetAdapterInfo retrieves details for a specific scheme.
func GetAdapterInfo(scheme string) (AdapterInfo, bool) {
	globalRegistry.mu.RLock()
	defer globalRegistry.mu.RUnlock()
	info, ok := globalRegistry.infos[scheme]
	return info, ok
}

// ParseScheme extracts the scheme (e.g., "postgres", "mysql") from a DSN.
// It prioritizes standard URI format "scheme://".
func ParseScheme(dsn string) (string, error) {
	parts := strings.SplitN(dsn, "://", 2)
	if len(parts) == 2 {
		return parts[0], nil
	}
	// Fallback/Validation logic can go here
	return "", fmt.Errorf("invalid DSN format: missing scheme (://)")
}