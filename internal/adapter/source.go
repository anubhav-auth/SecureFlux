package adapter

import (
	"context"

	"github.com/anubhav-auth/synq/internal/types"
)

type ResourceEstimate struct {
	RowCount   int64
	AvgRowSize int64 // in bytes
}

// SourceAdapter is the interface for reading data from a source system.
type SourceAdapter interface {
	// Connect initializes the connection to the source system.
	Connect(ctx context.Context, config AdapterConfig) error

	// Close terminates the connection and cleans up resources.
	Close() error

	// DiscoverResources lists all available resources (tables, collections) in the source.
	DiscoverResources(ctx context.Context) ([]types.Resource, error)

	// GetResourceSchema retrieves schema information for a specific resource.
	GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error)

	// GetDependencies returns a list of dependencies (e.g., Foreign Keys) between resources.
	GetDependencies(ctx context.Context) ([]types.Dependency, error)

	// StreamBatches returns a channel of GenericBatch objects for a specific resource.
	// OPTIMIZATION: Added lastPK for resumable streaming.
	StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error)

	// EstimateResourceSize returns row count and average row size for a resource.
	EstimateResourceSize(ctx context.Context, resource string) (*ResourceEstimate, error)

	// Capabilities returns the feature set of this adapter.
	Capabilities() SourceCapabilities
}