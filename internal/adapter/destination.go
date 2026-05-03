package adapter

import (
	"context"

	"github.com/anubhav-auth/synq/internal/types"
)

// DestinationAdapter is the interface for writing data to a destination system.
type DestinationAdapter interface {
	// Connect initializes the connection to the destination system.
	Connect(ctx context.Context, config AdapterConfig) error

	// Close terminates the connection and cleans up resources.
	Close() error

	// ValidateResource checks if the destination resource exists and is compatible.
	ValidateResource(ctx context.Context, resource string, schema *types.Schema) error

	// PrepareResource creates or alters the destination resource (if supported).
	PrepareResource(ctx context.Context, resource string, schema *types.Schema) error

	// GetResourceSchema retrieves the current schema of a destination resource.
	GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error)

	// AlterResource modifies the destination resource schema (e.g. ADD COLUMN).
	AlterResource(ctx context.Context, resource string, schema *types.Schema) error

	// WriteBatch writes a batch of records to the destination.
	// Returns a WriteResult with success/failure counts.
	WriteBatch(ctx context.Context, batch types.GenericBatch) (*WriteResult, error)

	// Commit finalizes the transaction (if supported).
	Commit(ctx context.Context) error

	// Capabilities returns the feature set of this adapter.
	Capabilities() DestinationCapabilities
}