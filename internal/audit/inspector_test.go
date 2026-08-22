package audit

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type MockSource struct {
	resources []types.Resource
	batches   []*types.GenericBatch
}

func (m *MockSource) Connect(ctx context.Context, config adapter.AdapterConfig) error { return nil }
func (m *MockSource) Close() error                                                    { return nil }
func (m *MockSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	return m.resources, nil
}
func (m *MockSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	return nil, nil
}
func (m *MockSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	return nil, nil
}
func (m *MockSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	out := make(chan *types.GenericBatch, len(m.batches))
	go func() {
		defer close(out)
		for _, b := range m.batches {
			if b.Resource == resource {
				out <- b
			}
		}
	}()
	return out, nil
}
func (m *MockSource) Capabilities() adapter.SourceCapabilities {
	return adapter.SourceCapabilities{}
}
func (m *MockSource) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	return &adapter.ResourceEstimate{RowCount: int64(len(m.batches))}, nil
}

func TestInspector(t *testing.T) {
	ctx := context.Background()

	mockSource := &MockSource{
		resources: []types.Resource{{Name: "users", Type: "table"}},
		batches: []*types.GenericBatch{
			{
				Resource: "users",
				Records: []types.GenericRecord{
					{
						Data: map[string]interface{}{
							"id":    1,
							"email": "test@example.com",
							"ssn":   "123-45-6789",
						},
					},
					{
						Data: map[string]interface{}{
							"id":      2,
							"profile": map[string]interface{}{"phone": "123-456-7890"}, // nested PII
						},
					},
				},
			},
		},
	}

	inspector := NewInspector(mockSource, "mock-dsn")
	err := inspector.Run(ctx)
	require.NoError(t, err)

	assert.Equal(t, 1, inspector.report.TablesScanned)
	assert.Equal(t, int64(2), inspector.report.RowsScanned)

	// Check findings
	assert.Len(t, inspector.report.Findings, 3, "Should have 3 distinct findings")

	// Verify specific patterns
	emailCount := 0
	ssnCount := 0
	phoneCount := 0
	for _, f := range inspector.report.Findings {
		assert.Equal(t, "users", f.Resource)
		switch f.Pattern {
		case PatternEmail:
			emailCount++
			assert.Equal(t, "email", f.Column)
		case PatternSSN:
			ssnCount++
			assert.Equal(t, "ssn", f.Column)
		case PatternPhone:
			phoneCount++
			assert.Equal(t, "profile.phone", f.Column)
		}
	}

	assert.Equal(t, 1, emailCount)
	assert.Equal(t, 1, ssnCount)
	assert.Equal(t, 1, phoneCount)

	// Test SaveReport
	tempFile := filepath.Join(t.TempDir(), "report.json")
	err = inspector.SaveReport(tempFile)
	require.NoError(t, err)
	assert.FileExists(t, tempFile)
}
