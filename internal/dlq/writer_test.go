package dlq

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDLQWriter_WriteAsync(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dlq.jsonl")

	writer, err := NewDLQWriter(path)
	require.NoError(t, err)

	row := map[string]interface{}{"id": 1, "name": "test"}
	err = writer.Write("users", row, errors.New("something went wrong"))
	assert.NoError(t, err)

	// Since it's async, it might not be written immediately.
	// But Close() should flush it.
	err = writer.Close()
	assert.NoError(t, err)

	// Verify the file content
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var failedRow FailedRow
	err = json.Unmarshal(data, &failedRow)
	require.NoError(t, err)

	assert.Equal(t, "users", failedRow.Table)
	assert.Equal(t, "test", failedRow.Row["name"])
	assert.Equal(t, "something went wrong", failedRow.Error)
}

func TestDLQWriter_PeriodicFlush(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dlq_flush.jsonl")

	writer, err := NewDLQWriter(path)
	require.NoError(t, err)
	defer writer.Close()

	row := map[string]interface{}{"id": 1}
	writer.Write("test", row, errors.New("err"))

	// Wait for periodic flush (ticker is 1s)
	time.Sleep(1500 * time.Millisecond)

	// Open file independently and read
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()

	scanner := bufio.NewScanner(f)
	assert.True(t, scanner.Scan(), "Should have flushed data to disk periodically")
}

func TestDLQWriter_HighVolume(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dlq_high.jsonl")

	writer, err := NewDLQWriter(path)
	require.NoError(t, err)

	numRows := 5000
	for i := 0; i < numRows; i++ {
		writer.Write("bench", map[string]interface{}{"i": i}, errors.New("fail"))
	}

	err = writer.Close()
	assert.NoError(t, err)

	// Count lines
	f, _ := os.Open(path)
	defer f.Close()
	scanner := bufio.NewScanner(f)
	count := 0
	for scanner.Scan() {
		count++
	}
	assert.Equal(t, numRows, count)
}
