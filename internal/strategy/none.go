package strategy

import (
	"github.com/anubhav-auth/synq/internal/types"
)

type NoOrderStrategy struct{}

func (s *NoOrderStrategy) Name() string {
	return "none"
}

func (s *NoOrderStrategy) RequiresMetadata() bool {
	return false
}

func (s *NoOrderStrategy) Validate(resources []types.Resource, deps []types.Dependency) error {
	return nil
}

func (s *NoOrderStrategy) Resolve(resources []types.Resource, deps []types.Dependency) ([]string, error) {
	// Return in discovery order (preserve input order)
	result := make([]string, len(resources))
	for i, r := range resources {
		result[i] = r.Name
	}
	return result, nil
}