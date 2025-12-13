// tests/phase24_verification_test.go
package tests

import (
	"bytes"
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/cli"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

// --- Mock Infrastructure for CLI Testing ---

type MockAdapter struct {
	caps adapter.SourceCapabilities
}

func (m *MockAdapter) Connect(ctx context.Context, config adapter.AdapterConfig) error { return nil }
func (m *MockAdapter) Close() error                                                    { return nil }
func (m *MockAdapter) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	return []types.Resource{{Name: "table1"}}, nil
}
func (m *MockAdapter) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	return nil, nil
}
func (m *MockAdapter) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	// Return a dependency to test topological sort selection
	if m.caps.HasDependencies {
		return []types.Dependency{{From: "table1", To: "table2"}}, nil
	}
	return nil, nil
}
func (m *MockAdapter) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) {
	return nil, nil
}
func (m *MockAdapter) Capabilities() adapter.SourceCapabilities { return m.caps }

// Destination Mock
type MockDestAdapter struct {
	caps adapter.DestinationCapabilities
}

func (m *MockDestAdapter) Connect(ctx context.Context, config adapter.AdapterConfig) error { return nil }
func (m *MockDestAdapter) Close() error                                                    { return nil }
func (m *MockDestAdapter) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}
func (m *MockDestAdapter) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}
func (m *MockDestAdapter) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	return &adapter.WriteResult{}, nil
}
func (m *MockDestAdapter) Commit(ctx context.Context) error { return nil }
func (m *MockDestAdapter) Capabilities() adapter.DestinationCapabilities { return m.caps }

func registerMocks() {
	// Register a schema-less source (like MongoDB)
	srcCaps := adapter.SourceCapabilities{HasSchema: false, HasDependencies: false}
	adapter.RegisterSource("mock-nosql", "Mock NoSQL", srcCaps, func(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
		return &MockAdapter{caps: srcCaps}, nil
	})

	// Register a schema-required destination (like MySQL)
	destCaps := adapter.DestinationCapabilities{RequiresSchema: true, SupportsTransactions: true}
	adapter.RegisterDestination("mock-sql", "Mock SQL", destCaps, func(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
		return &MockDestAdapter{caps: destCaps}, nil
	})
	
	// Register a dependency-heavy source (like Postgres)
	depCaps := adapter.SourceCapabilities{HasSchema: true, HasDependencies: true}
	adapter.RegisterSource("mock-dep", "Mock Dep", depCaps, func(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
		return &MockAdapter{caps: depCaps}, nil
	})
}

func executeCLI(args ...string) string {
	cmd := cli.GetRootCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs(args)
	// Reset Viper to avoid pollution between tests
	viper.Reset()
	cmd.Execute()
	return buf.String()
}

// --- Verification Tests ---

func TestPhase24_Verification(t *testing.T) {
	registerMocks()

	// 1. Verify: synq adapters lists all registered adapters
	t.Run("Verify_Adapters_List", func(t *testing.T) {
		output := executeCLI("adapters")
		
		// Check standard adapters
		assert.Contains(t, output, "postgres://", "Should list postgres")
		assert.Contains(t, output, "mysql://", "Should list mysql")
		assert.Contains(t, output, "sqlite://", "Should list sqlite")
		assert.Contains(t, output, "mongodb://", "Should list mongodb")
		
		// Check our mocks
		assert.Contains(t, output, "mock-nosql://", "Should list mock source")
	})

	// 2. Verify: synq validate correctly identifies compatibility issues
	t.Run("Verify_Validate_Compatibility", func(t *testing.T) {
		// Scenario: Schema-less source -> Schema-required dest
		// Should trigger warning defined in capabilities.go
		output := executeCLI("validate", "--source", "mock-nosql://src", "--dest", "mock-sql://dest")
		
		assert.Contains(t, output, "Compatibility Analysis")
		assert.Contains(t, output, "[WARNING]", "Should detect compatibility warning")
		assert.Contains(t, output, "schema-less", "Should identify schema mismatch")
	})

	// 3. Verify: --strategy flag correctly overrides automatic selection
	t.Run("Verify_Strategy_Override", func(t *testing.T) {
		// Case A: Default behavior (Mock Dep has dependencies -> Auto should be topological)
		outputAuto := executeCLI("validate", "--source", "mock-dep://src", "--dest", "mock-sql://dest")
		assert.Contains(t, outputAuto, "Dependency Strategy: topological")

		// Case B: Manual override to alphabetical
		outputOverride := executeCLI("validate", "--source", "mock-dep://src", "--dest", "mock-sql://dest", "--strategy", "alphabetical")
		assert.Contains(t, outputOverride, "Dependency Strategy: alphabetical")
	})

	// 4. Verify: Help text is accurate and complete
	t.Run("Verify_Help_Text", func(t *testing.T) {
		// Check migrate help for new flags
		outputMigrate := executeCLI("migrate", "--help")
		assert.Contains(t, outputMigrate, "--strategy", "Migrate help should list --strategy")
		assert.Contains(t, outputMigrate, "topological", "Help should list strategy options")

		// Check adapters help
		outputAdapters := executeCLI("adapters", "--help")
		assert.Contains(t, outputAdapters, "List available", "Adapters help should exist")
		
		// Check validate help
		outputValidate := executeCLI("validate", "--help")
		assert.Contains(t, outputValidate, "pre-flight validation", "Validate help should exist")
	})
}