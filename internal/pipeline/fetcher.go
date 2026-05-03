// internal/pipeline/fetcher.go
package pipeline

import (
	"context"
	"fmt"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type Fetcher struct {
	source     adapter.SourceAdapter
	// OPTIMIZATION: Removed local batchPool (Source uses Global Pool internally)
	batchSize  int
	bufferSize int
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

func (f *Fetcher) Start(ctx context.Context, resource string) <-chan *types.GenericBatch {
	// OPTIMIZATION: Use a buffered channel (Prefetching).
	// Tuning channel buffers based on workers and batch_size hides IO latency.
	out := make(chan *types.GenericBatch, f.bufferSize)

	go func() {
		defer close(out)

		// Call the adapter's stream method
		stream, err := f.source.StreamBatches(ctx, resource, f.batchSize)
		if err != nil {
			// In a real scenario, we might send an error batch or log via a robust error reporter.
			// For now, we log to stdout/stderr via the orchestrator's logger context or print.
			fmt.Printf("Error starting stream for %s: %v\n", resource, err)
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