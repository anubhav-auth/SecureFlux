// tests/regression/golden_test.go
package regression

import (
    "os"
    "path/filepath"
    "testing"
    "github.com/stretchr/testify/assert"
)

func verifyGoldenFile(t *testing.T, actualContent []byte, goldenFile string) {
    path := filepath.Join("testdata", goldenFile)
    
    // Uncomment to update golden files
    // os.WriteFile(path, actualContent, 0644)

    expected, err := os.ReadFile(path)
    if os.IsNotExist(err) {
        t.Fatalf("Golden file %s does not exist. Run with update flag to create.", path)
    }
    
    // Simple string comparison (for JSON, you might want structure equality)
    assert.JSONEq(t, string(expected), string(actualContent))
}