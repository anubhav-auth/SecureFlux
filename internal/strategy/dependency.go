package strategy

import (
	"github.com/anubhav-auth/synq/internal/types"
)

// DependencyStrategy defines how to order resources for migration.
type DependencyStrategy interface {
	// Name returns the unique identifier of the strategy (e.g., "topological")
	Name() string

	// RequiresMetadata returns true if the strategy needs Foreign Key/Dependency information
	RequiresMetadata() bool

	// Resolve determines the migration order of resources.
	Resolve(resources []types.Resource, deps []types.Dependency) ([]string, error)

	// Validate checks if the resources and dependencies are valid for this strategy.
	Validate(resources []types.Resource, deps []types.Dependency) error
}