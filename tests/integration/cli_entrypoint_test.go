package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	binaryPath string
)

func TestMain(m *testing.M) {
	// 1. Compile the binary once for all CLI tests
	binName := "synq-test"
	if runtimeOS := os.Getenv("GOOS"); runtimeOS == "windows" {
		binName += ".exe"
	}
	
	// Assuming running from project root or tests/integration
	rootDir, err := os.Getwd()
	if err != nil {
		fmt.Printf("Failed to get working dir: %v\n", err)
		os.Exit(1)
	}
	
	// Navigate up if running inside tests/integration
	if filepath.Base(rootDir) == "integration" {
		rootDir = filepath.Dir(filepath.Dir(rootDir))
	}

	binaryPath = filepath.Join(rootDir, "bin", binName)

	// Ensure bin dir exists
	_ = os.MkdirAll(filepath.Dir(binaryPath), 0755)

	// Build
	fmt.Println("Compiling binary for integration tests...")
	cmd := exec.Command("go", "build", "-o", binaryPath, "./cmd/synq")
	cmd.Dir = rootDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Printf("Failed to compile binary: %v\n", err)
		os.Exit(1)
	}

	// 2. Run Tests
	exitCode := m.Run()

	// 3. Cleanup
	os.Remove(binaryPath)
	os.Exit(exitCode)
}

func TestCLI_Version(t *testing.T) {
	// Simple sanity check that the binary runs
	cmd := exec.Command(binaryPath, "version")
	output, err := cmd.CombinedOutput()
	
	require.NoError(t, err, "Binary execution failed: %s", output)
	assert.Contains(t, string(output), "Synq v", "Output should contain version info")
}

func TestCLI_Adapters(t *testing.T) {
	// Verify plugins are registered and visible
	cmd := exec.Command(binaryPath, "adapters")
	output, err := cmd.CombinedOutput()
	
	require.NoError(t, err, "Binary execution failed: %s", output)
	outStr := string(output)
	
	assert.Contains(t, outStr, "postgres://", "Should list Postgres adapter")
	assert.Contains(t, outStr, "mysql://", "Should list MySQL adapter")
	assert.Contains(t, outStr, "sqlite://", "Should list SQLite adapter")
	assert.Contains(t, outStr, "mongodb://", "Should list MongoDB adapter")
}

func TestCLI_Help(t *testing.T) {
	cmd := exec.Command(binaryPath, "--help")
	output, err := cmd.CombinedOutput()
	
	require.NoError(t, err)
	assert.Contains(t, string(output), "Usage:", "Should show usage info")
}