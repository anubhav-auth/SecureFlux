package strategy

import (
	"sort"

	"github.com/anubhav-auth/synq/internal/types"
)

type AlphabeticalStrategy struct{}

func (s *AlphabeticalStrategy) Name() string {
	return "alphabetical"
}

func (s *AlphabeticalStrategy) RequiresMetadata() bool {
	return false
}

func (s *AlphabeticalStrategy) Validate(resources []types.Resource, deps []types.Dependency) error {
	return nil
}

func (s *AlphabeticalStrategy) Resolve(resources []types.Resource, deps []types.Dependency) ([]string, error) {
	names := make([]string, len(resources))
	for i, r := range resources {
		names[i] = r.Name
	}
	sort.Strings(names)
	return names, nil
}