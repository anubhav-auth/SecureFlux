package tests

import (
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	// Import the test suite with an alias to avoid conflict with stdlib "testing"
	adaptertest "github.com/anubhav-auth/synq/internal/adapter/testing"
	"github.com/anubhav-auth/synq/internal/types"
)

// --- Mock Adapter Implementation for Compliance Testing ---

// SuiteMockSource satisfies adapter.SourceAdapter
type SuiteMockSource struct{}

func (m *SuiteMockSource) Connect(ctx context.Context, config adapter.AdapterConfig) error { return nil }
func (m *SuiteMockSource) Close() error { return nil }
func (m *SuiteMockSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	return []types.Resource{{Name: "test_res"}}, nil
}
func (m *SuiteMockSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	return nil, nil
}
func (m *SuiteMockSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	return nil, nil
}
func (m *SuiteMockSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) {
	out := make(chan types.GenericBatch, 1)
	go func() {
		defer close(out)
		// Simulate streaming one batch
		out <- types.GenericBatch{
			Resource: resource,
			Records: []types.GenericRecord{
				{ID: "1", Data: map[string]interface{}{"key": "value"}},
			},
		}
	}()
	return out, nil
}
func (m *SuiteMockSource) Capabilities() adapter.SourceCapabilities {
	return adapter.SourceCapabilities{HasSchema: false}
}

// SuiteMockDest satisfies adapter.DestinationAdapter
type SuiteMockDest struct{}

func (m *SuiteMockDest) Connect(ctx context.Context, config adapter.AdapterConfig) error { return nil }
func (m *SuiteMockDest) Close() error { return nil }
func (m *SuiteMockDest) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}
func (m *SuiteMockDest) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}
func (m *SuiteMockDest) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	return &adapter.WriteResult{
		RowsWritten: int64(len(batch.Records)),
	}, nil
}
func (m *SuiteMockDest) Commit(ctx context.Context) error { return nil }
func (m *SuiteMockDest) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{SupportsBulkInsert: true}
}

// --- Verification Test ---

func TestPhase25_SDK_Compliance(t *testing.T) {
	// This test verifies that our new AdapterTestSuite correctly validates 
	// a compliant adapter (our mocks above).
	
	suite := &adaptertest.AdapterTestSuite{
		Name: "SDK Verification Mock",
		Setup: func() (adapter.SourceAdapter, adapter.DestinationAdapter, error) {
			return &SuiteMockSource{}, &SuiteMockDest{}, nil
		},
		Teardown:   func() {},
		Resource:   "test_res",
		SampleData: []types.GenericRecord{{ID: "1", Data: map[string]interface{}{"key": "value"}}},
	}

	// Run the suite. If the suite logic is correct and our mocks are compliant, this passes.
	suite.Run(t)
}