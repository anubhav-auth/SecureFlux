package dlq

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
)

// FailedRow represents the structure written to the DLQ file.
// Requirement: FR-Q02 [cite: 116]
type FailedRow struct {
	Timestamp string                 `json:"timestamp"`
	Table     string                 `json:"table"`
	Row       map[string]interface{} `json:"data"`
	Error     string                 `json:"error"`
}

// FIX #4: DLQWriter now uses a buffered writer and a channel-based async write path.
// Instead of acquiring a mutex + doing JSON encode + disk I/O on every failed row,
// rows are sent to a channel and processed by a single goroutine with a bufio.Writer.
type DLQWriter struct {
	file    *os.File
	buf     *bufio.Writer
	enc     *json.Encoder
	entryCh chan FailedRow
	done    chan struct{}
	mu      sync.RWMutex // FIX: Protect against writes after close
	closed  bool         // FIX: Track closed state
	once    sync.Once
}

const dlqChannelBuffer = 4096 // Buffer up to 4096 failed rows before blocking

// NewDLQWriter creates/opens the DLQ file with secure permissions.
// Requirement: FR-Q05, TR-25 [cite: 116, 135]
func NewDLQWriter(path string) (*DLQWriter, error) {
	// Open file for appending, create if not exists.
	// 0600 permissions: Read/Write for owner only.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("failed to open DLQ file: %w", err)
	}

	// FIX #4: Wrap in a bufio.Writer to batch small writes into larger I/O operations
	bw := bufio.NewWriterSize(f, 64*1024) // 64KB write buffer

	w := &DLQWriter{
		file:    f,
		buf:     bw,
		enc:     json.NewEncoder(bw),
		entryCh: make(chan FailedRow, dlqChannelBuffer),
		done:    make(chan struct{}),
	}

	// Start background writer goroutine
	go w.processEntries()

	return w, nil
}

// processEntries drains the entry channel and writes to disk.
// This runs on a single goroutine, eliminating the need for a mutex.
func (w *DLQWriter) processEntries() {
	// Periodic flush ticker to ensure entries reach disk even under low volume
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case entry, ok := <-w.entryCh:
			if !ok {
				// Channel closed, flush and exit
				if err := w.buf.Flush(); err != nil {
					log.Warn().Err(err).Msg("Failed to flush DLQ buffer on close")
				}
				close(w.done)
				return
			}
			if err := w.enc.Encode(entry); err != nil {
				log.Warn().Err(err).Msg("Failed to encode DLQ entry")
			}
		case <-ticker.C:
			// Periodic flush to ensure data reaches disk
			if err := w.buf.Flush(); err != nil {
				log.Warn().Err(err).Msg("Failed to periodic-flush DLQ buffer")
			}
		}
	}
}

// Write sends a failed row to the DLQ channel for async writing.
// This is non-blocking as long as the channel buffer has capacity.
func (w *DLQWriter) Write(tableName string, row types.Row, errMsg error) (err error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return fmt.Errorf("DLQ writer is closed")
	}

	// AUDIT FIX #10: a nil error must not panic; record it explicitly.
	errMsgText := "<nil>"
	if errMsg != nil {
		errMsgText = errMsg.Error()
	}

	entry := FailedRow{
		Timestamp: time.Now().Format(time.RFC3339),
		Table:     tableName,
		Row:       row,
		Error:     errMsgText,
	}

	// AUDIT FIX #11: a concurrent Close() can close entryCh between the
	// closed-check above and our send. The RWMutex cannot prevent that
	// (Close only takes the write lock, not channel ownership), so recover
	// from the send-on-closed-channel panic and report it as an error.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("DLQ writer closed during write")
		}
	}()

	select {
	case w.entryCh <- entry:
		return nil
	default:
		// Channel full — fall through to blocking send to maintain data integrity
		select {
		case w.entryCh <- entry:
			return nil
		case <-w.done: // In case it closes while we wait
			return fmt.Errorf("DLQ writer closed while waiting for buffer")
		}
	}
}

func (w *DLQWriter) Close() error {
	w.once.Do(func() {
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()

		close(w.entryCh) // Signal the writer goroutine to stop
		<-w.done         // Wait for it to finish flushing

		// AUDIT FIX #11: file close belongs inside once.Do. Previously a
		// second concurrent caller could reach file.Close() while the first
		// caller's flusher was still draining (double close / mid-flush close).
		if err := w.buf.Flush(); err != nil {
			log.Warn().Err(err).Msg("Failed final DLQ buffer flush on close")
		}
		if err := w.file.Close(); err != nil {
			log.Warn().Err(err).Msg("Failed to close DLQ file")
		}
	})
	return nil
}