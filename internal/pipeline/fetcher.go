// internal/pipeline/fetcher.go
package pipeline

import (
	"context"
	"fmt"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type Fetcher struct {
	source    adapter.SourceAdapter
	// OPTIMIZATION: Removed local batchPool (Source uses Global Pool internally)
	batchSize int
}

// Updated Signature: Removed batchPool argument
func NewFetcher(source adapter.SourceAdapter, batchSize int) *Fetcher {
	return &Fetcher{
		source:    source,
		batchSize: batchSize,
	}
}

func (f *Fetcher) Start(ctx context.Context, resource string) <-chan *types.GenericBatch {
	// OPTIMIZATION: Use a buffered channel (Prefetching).
	// Size 10 allows the source to read ahead up to 10 batches while
	// the pipeline is busy processing/writing. This smooths out IO latency spikes.
	out := make(chan *types.GenericBatch, 10)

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

		for batchVal := range stream {
			// The adapter returns a value (GenericBatch).
			// We get a pointer to pass through the pipeline.
			// Note: The internal slices in batchVal are already allocated from the Global Pool by the Source.
			batchPtr := new(types.GenericBatch)
			*batchPtr = batchVal

			select {
			case out <- batchPtr:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out
}