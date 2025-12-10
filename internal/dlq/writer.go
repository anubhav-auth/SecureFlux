package dlq

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/anubhav-auth/synq/internal/types"
)

// FailedRow represents the structure written to the DLQ file.
// Requirement: FR-Q02 [cite: 116]
type FailedRow struct {
	Timestamp string                 `json:"timestamp"`
	Table     string                 `json:"table"`
	Row       map[string]interface{} `json:"data"`
	Error     string                 `json:"error"`
}

type DLQWriter struct {
	file *os.File
	mu   sync.Mutex
	enc  *json.Encoder
}

// NewDLQWriter creates/opens the DLQ file with secure permissions.
// Requirement: FR-Q05, TR-25 [cite: 116, 135]
func NewDLQWriter(path string) (*DLQWriter, error) {
	// Open file for appending, create if not exists.
	// 0600 permissions: Read/Write for owner only.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("failed to open DLQ file: %w", err)
	}

	return &DLQWriter{
		file: f,
		enc:  json.NewEncoder(f),
	}, nil
}

// Write saves a failed row to the DLQ.
func (w *DLQWriter) Write(tableName string, row types.Row, errMsg error) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	entry := FailedRow{
		Timestamp: time.Now().Format(time.RFC3339),
		Table:     tableName,
		Row:       row,
		Error:     errMsg.Error(),
	}

	if err := w.enc.Encode(entry); err != nil {
		return fmt.Errorf("failed to encode DLQ entry: %w", err)
	}
	return nil
}

func (w *DLQWriter) Close() error {
	return w.file.Close()
}