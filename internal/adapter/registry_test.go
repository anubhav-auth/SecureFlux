// internal/adapter/registry_test.go
package adapter

import (
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

// --- Mock Implementations for Testing ---

type MockSource struct{}
func (m *MockSource) Connect(ctx context.Context, config AdapterConfig) error { return nil }
func (m *MockSource) Close() error { return nil }
func (m *MockSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) { return nil, nil }
func (m *MockSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) { return nil, nil }
func (m *MockSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) { return nil, nil }
func (m *MockSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) { return nil, nil }
func (m *MockSource) Capabilities() SourceCapabilities { return SourceCapabilities{} }

type MockDest struct{}
func (m *MockDest) Connect(ctx context.Context, config AdapterConfig) error { return nil }
func (m *MockDest) Close() error { return nil }
func (m *MockDest) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error { return nil }
func (m *MockDest) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error { return nil }
func (m *MockDest) WriteBatch(ctx context.Context, batch types.GenericBatch) (*WriteResult, error) { return nil, nil }
func (m *MockDest) Commit(ctx context.Context) error { return nil }
func (m *MockDest) Capabilities() DestinationCapabilities { return DestinationCapabilities{} }

// --- Tests ---

func TestRegistry_RegistrationAndRetrieval(t *testing.T) {
	// 1. Register Mock Adapters
	RegisterSource("mock-src", "Mock Source", SourceCapabilities{}, func(cfg AdapterConfig) (SourceAdapter, error) {
		return &MockSource{}, nil
	})

	RegisterDestination("mock-dest", "Mock Destination", DestinationCapabilities{}, func(cfg AdapterConfig) (DestinationAdapter, error) {
		return &MockDest{}, nil
	})

	// 2. Test GetSource
	src, err := GetSource("mock-src://localhost:1234", nil)
	assert.NoError(t, err)
	assert.NotNil(t, src)
	assert.IsType(t, &MockSource{}, src)

	// 3. Test GetDestination
	dest, err := GetDestination("mock-dest://user:pass@host/db", nil)
	assert.NoError(t, err)
	assert.NotNil(t, dest)
	assert.IsType(t, &MockDest{}, dest)

	// 4. Test Unknown Scheme
	_, err = GetSource("unknown://foo", nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no source adapter found")
}

func TestRegistry_ListAdapters(t *testing.T) {
	// Register a unique adapter for this test
	RegisterSource("list-test", "List Test", SourceCapabilities{}, func(cfg AdapterConfig) (SourceAdapter, error) {
		return &MockSource{}, nil
	})

	adapters := ListAdapters()
	found := false
	for _, a := range adapters {
		if a.Scheme == "list-test" {
			found = true
			assert.Equal(t, "List Test", a.Name)
			assert.Contains(t, a.Roles, "source")
		}
	}
	assert.True(t, found, "Newly registered adapter should be in the list")
}

func TestParseScheme(t *testing.T) {
	tests := []struct {
		dsn     string
		want    string
		wantErr bool
	}{
		{"postgres://user:pass@localhost:5432/db", "postgres", false},
		{"mysql://root:root@tcp(127.0.0.1:3306)/test", "mysql", false},
		{"sqlite:///absolute/path/to/file.db", "sqlite", false},
		{"invalid-dsn-format", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.dsn, func(t *testing.T) {
			got, err := ParseScheme(tt.dsn)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseScheme() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseScheme() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRegistry_BidirectionalRegistration(t *testing.T) {
	// Test an adapter that is both source and destination
	RegisterSource("bidi", "Bidirectional", SourceCapabilities{}, func(cfg AdapterConfig) (SourceAdapter, error) {
		return &MockSource{}, nil
	})
	RegisterDestination("bidi", "Bidirectional", DestinationCapabilities{}, func(cfg AdapterConfig) (DestinationAdapter, error) {
		return &MockDest{}, nil
	})

	adapters := ListAdapters()
	for _, a := range adapters {
		if a.Scheme == "bidi" {
			assert.Contains(t, a.Roles, "source")
			assert.Contains(t, a.Roles, "destination")
			assert.Equal(t, 2, len(a.Roles))
		}
	}
}