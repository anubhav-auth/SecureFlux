// internal/adapter/stream_error.go
package adapter

import (
	"context"
	"sync"

	"github.com/anubhav-auth/synq/internal/types"
)

// AUDIT FIX #14: streaming producers previously signalled failure only via
// logs; consumers saw a closed channel indistinguishable from clean EOF,
// so a failed source migrated as a 0-row table.
//
// StreamErrTracker captures the terminal producer error so it can be
// surfaced after the batch channel drains.
type StreamErrTracker struct {
	mu  sync.Mutex
	err error
}

// SetStreamErr records the first terminal error; subsequent calls are no-ops.
func (t *StreamErrTracker) SetStreamErr(err error) {
	if err == nil {
		return
	}
	t.mu.Lock()
	if t.err == nil {
		t.err = err
	}
	t.mu.Unlock()
}

// StreamErr returns the captured terminal error, if any.
func (t *StreamErrTracker) StreamErr() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// ErrorAwareSource is implemented by sources whose StreamBatches producers
// record terminal errors. Consumers SHOULD check StreamErr() after draining
// the batch channel: a closed channel means "no more batches", not success.
type ErrorAwareSource interface {
	StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error)
	StreamErr() error
}
