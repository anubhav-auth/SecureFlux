package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdapterInitCommand(t *testing.T) {
	// Create a temporary directory for the test
	tempDir := t.TempDir()
	
	// Change working directory to temp dir
	originalWD, err := os.Getwd()
	require.NoError(t, err)
	defer os.Chdir(originalWD)
	
	err = os.Chdir(tempDir)
	require.NoError(t, err)

	// Create dummy go.mod so 'go build' works
	err = os.WriteFile("go.mod", []byte("module github.com/anubhav-auth/synq\n\ngo 1.25.5\n"), 0644)
	require.NoError(t, err)

	// Mock the types and adapter packages since the generated code imports them
	err = os.MkdirAll(filepath.Join("internal", "types"), 0755)
	require.NoError(t, err)
	err = os.WriteFile(filepath.Join("internal", "types", "types.go"), []byte(`package types
type Resource struct{}
type Schema struct{}
type Dependency struct{}
type GenericBatch struct{ Records []interface{} }
`), 0644)
	require.NoError(t, err)

	err = os.MkdirAll(filepath.Join("internal", "adapter"), 0755)
	require.NoError(t, err)
	err = os.WriteFile(filepath.Join("internal", "adapter", "adapter.go"), []byte(`package adapter
import "context"
import "github.com/anubhav-auth/synq/internal/types"

var _ context.Context
var _ types.Resource

type AdapterConfig struct {
	DSN string
	Options map[string]string
}
// Mirror the real interface shape (incl. StreamBatches lastPK param and
// EstimateResourceSize) so scaffolded code must actually satisfy it.
type SourceAdapter interface {
	Connect(ctx context.Context, config AdapterConfig) error
	Close() error
	Capabilities() SourceCapabilities
	StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error)
	EstimateResourceSize(ctx context.Context, resource string) (*ResourceEstimate, error)
}
type DestinationAdapter interface{}
type SourceCapabilities struct{}
type DestinationCapabilities struct{}
type WriteResult struct{ RowsWritten int64 }
type ResourceEstimate struct{ RowCount int64; AvgRowSize int64 }
`), 0644)
	require.NoError(t, err)


	// Run the init command
	cmd := &cobra.Command{}
	cmd.AddCommand(adapterInitCmd)
	cmd.SetArgs([]string{"init", "testdb"})
	err = cmd.Execute()
	require.NoError(t, err)

	// Verify files were created
	adapterDir := "testdb-adapter"
	assert.DirExists(t, adapterDir)
	assert.FileExists(t, filepath.Join(adapterDir, "source.go"))
	assert.FileExists(t, filepath.Join(adapterDir, "destination.go"))

	// Verify the code compiles
	buildCmd := exec.Command("go", "build", "./...")
	buildCmd.Dir = tempDir
	output, err := buildCmd.CombinedOutput()
	assert.NoError(t, err, "Generated adapter code failed to compile:\n%s", output)
}
