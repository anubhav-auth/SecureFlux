package strategy

import (
	"fmt"

	"github.com/anubhav-auth/synq/internal/types"
)

type ExplicitOrderStrategy struct {
	Order []string
}

func NewExplicitOrderStrategy(order []string) *ExplicitOrderStrategy {
	return &ExplicitOrderStrategy{Order: order}
}

func (s *ExplicitOrderStrategy) Name() string {
	return "explicit"
}

func (s *ExplicitOrderStrategy) RequiresMetadata() bool {
	return false
}

func (s *ExplicitOrderStrategy) Validate(resources []types.Resource, deps []types.Dependency) error {
	if len(s.Order) == 0 {
		return fmt.Errorf("explicit strategy requires a non-empty resource_order in config")
	}
	// Warning: We could validate that all resources in 'Order' actually exist in 'resources',
	// but strictly speaking, the user might intentionally list subsets.
	return nil
}

func (s *ExplicitOrderStrategy) Resolve(resources []types.Resource, deps []types.Dependency) ([]string, error) {
	// We return the user's order exactly.
	// Optionally, we could append unlisted resources at the end or error out.
	// For v2, let's assume we return exactly what's requested, filtering invalid ones if necessary,
	// or trusting the user. Let's return the intersection to be safe.
	
	validMap := make(map[string]bool)
	for _, r := range resources {
		validMap[r.Name] = true
	}

	var result []string
	for _, name := range s.Order {
		if validMap[name] {
			result = append(result, name)
		}
	}
	return result, nil
}