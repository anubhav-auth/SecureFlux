// internal/pipeline/fetcher.go
package pipeline

import (
	"context"
	"fmt"
	"sync"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
)

type Fetcher struct {
	source     adapter.SourceAdapter
	// OPTIMIZATION: Removed local batchPool (Source uses Global Pool internally)
	batchSize  int
	bufferSize int

	// AUDIT FIX #14: terminal stream error, set when the producer fails.
	errOnce sync.Once
	err     error
	lastCtx context.Context
}

// Updated Signature: Added bufferSize argument
func NewFetcher(source adapter.SourceAdapter, batchSize int, bufferSize int) *Fetcher {
	if bufferSize < 1 {
		bufferSize = 10 // Fallback
	}
	return &Fetcher{
		source:     source,
		batchSize:  batchSize,
		bufferSize: bufferSize,
	}
}

// Err returns the terminal stream error, if any. Call AFTER draining the
// batch channel returned by Start. A closed channel means "no more batches",
// not success — a mid-stream failure is reported here.
func (f *Fetcher) Err() error {
	f.errOnce.Do(func() {
		var cancelled bool
		select {
		case <-f.lastCtx.Done():
			cancelled = true
		default:
		}
		if cancelled {
			// The resource context was cancelled; any producer error is a
			// consequence of our own shutdown, not a real failure.
			return
		}
		if eas, ok := f.source.(adapter.ErrorAwareSource); ok {
			f.err = eas.StreamErr()
		}
	})
	return f.err
}

func (f *Fetcher) Start(ctx context.Context, resource string, lastPK interface{}) <-chan *types.GenericBatch {
	// OPTIMIZATION: Use a buffered channel (Prefetching).
	// Tuning channel buffers based on workers and batch_size hides IO latency.
	f.lastCtx = ctx
	out := make(chan *types.GenericBatch, f.bufferSize)

	go func() {
		defer close(out)

		// Call the adapter's stream method
		stream, err := f.source.StreamBatches(ctx, resource, f.batchSize, lastPK)
		if err != nil {
			// AUDIT FIX #14: recorded so executeResource can fail this
			// resource instead of silently migrating it as a 0-row table.
			log.Error().Err(err).Str("resource", resource).Msg("Failed to start stream")
			f.errOnce.Do(func() { f.err = fmt.Errorf("failed to start stream for %s: %w", resource, err) })
			return
		}

		for batch := range stream {
			select {
			case out <- batch:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out
}