package dlq

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regression test for AUDIT.md issue #10: Write with a nil error must not panic.
func TestDLQWriter_WriteNilError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dlq.jsonl")
	writer, err := NewDLQWriter(path)
	require.NoError(t, err)

	assert.NotPanics(t, func() {
		err := writer.Write("users", map[string]interface{}{"id": 1}, nil)
		assert.NoError(t, err)
	})

	require.NoError(t, writer.Close())

	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	scanner := bufio.NewScanner(f)
	require.True(t, scanner.Scan())
	var entry FailedRow
	require.NoError(t, json.Unmarshal(scanner.Bytes(), &entry))
	assert.Equal(t, "<nil>", entry.Error)
}

// Regression test for AUDIT.md issue #11: concurrent Write + Close must not
// panic on send-to-closed-channel and must not double-close the file.
func TestDLQWriter_ConcurrentWriteClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dlq.jsonl")
	writer, err := NewDLQWriter(path)
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			// Errors are acceptable after close; panics are not.
			_ = writer.Write("users", map[string]interface{}{"id": n}, errors.New("x"))
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		assert.NoError(t, writer.Close())
	}()
	wg.Wait()

	// Second Close must be a no-op (once) and must not error.
	assert.NoError(t, writer.Close())
}
