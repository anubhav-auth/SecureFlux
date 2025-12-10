package dlq

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/anubhav-auth/synq/internal/types"
)

func TestDLQWriter(t *testing.T) {
	// 1. Create Temp File
	tmpFile, err := os.CreateTemp("", "dlq_test_*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name()) // Clean up

	// Close immediately so DLQWriter can open it
	tmpFile.Close()

	// 2. Initialize Writer
	w, err := NewDLQWriter(tmpFile.Name())
	if err != nil {
		t.Fatalf("Failed to create DLQ writer: %v", err)
	}

	// 3. Write a Failed Row
	row := types.Row{"id": 1, "email": "bad@example.com"}
	writeErr := w.Write("users", row, errors.New("unique constraint violation"))
	if writeErr != nil {
		t.Errorf("Write failed: %v", writeErr)
	}

	w.Close()

	// 4. Verify Content
	f, err := os.Open(tmpFile.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	if !scanner.Scan() {
		t.Fatal("Expected at least one line in DLQ file")
	}

	var saved FailedRow
	if err := json.Unmarshal(scanner.Bytes(), &saved); err != nil {
		t.Fatalf("Failed to parse DLQ entry: %v", err)
	}

	if saved.Table != "users" {
		t.Errorf("Expected table 'users', got '%s'", saved.Table)
	}
	if saved.Error != "unique constraint violation" {
		t.Errorf("Expected error message mismatch, got '%s'", saved.Error)
	}
}