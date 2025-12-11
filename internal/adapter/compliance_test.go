package adapter

import (
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/types"
)

// PlaceholderSource is a dummy implementation to verify SourceAdapter interface compliance.
type PlaceholderSource struct{}

func (p *PlaceholderSource) Connect(ctx context.Context, config AdapterConfig) error { return nil }
func (p *PlaceholderSource) Close() error { return nil }
func (p *PlaceholderSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) { return nil, nil }
func (p *PlaceholderSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) { return nil, nil }
func (p *PlaceholderSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) { return nil, nil }
func (p *PlaceholderSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) { return nil, nil }
func (p *PlaceholderSource) Capabilities() SourceCapabilities { return SourceCapabilities{} }

// PlaceholderDestination is a dummy implementation to verify DestinationAdapter interface compliance.
type PlaceholderDestination struct{}

func (p *PlaceholderDestination) Connect(ctx context.Context, config AdapterConfig) error { return nil }
func (p *PlaceholderDestination) Close() error { return nil }
func (p *PlaceholderDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error { return nil }
func (p *PlaceholderDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error { return nil }
func (p *PlaceholderDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*WriteResult, error) { return nil, nil }
func (p *PlaceholderDestination) Commit(ctx context.Context) error { return nil }
func (p *PlaceholderDestination) Capabilities() DestinationCapabilities { return DestinationCapabilities{} }

func TestInterfaceCompliance(t *testing.T) {
	// Compile-time check: If these assignments fail, the structs do not implement the interfaces.
	var _ SourceAdapter = &PlaceholderSource{}
	var _ DestinationAdapter = &PlaceholderDestination{}
}