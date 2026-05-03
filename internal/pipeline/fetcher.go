// internal/pipeline/fetcher.go
package pipeline

import (
	"context"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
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

func (f *Fetcher) Start(ctx context.Context, resource string, lastPK interface{}) <-chan *types.GenericBatch {
	// OPTIMIZATION: Use a buffered channel (Prefetching).
	// Tuning channel buffers based on workers and batch_size hides IO latency.
	out := make(chan *types.GenericBatch, f.bufferSize)

	go func() {
		defer close(out)

		// Call the adapter's stream method
		stream, err := f.source.StreamBatches(ctx, resource, f.batchSize, lastPK)
		if err != nil {
			// FIX #13: Use structured logging instead of fmt.Printf.
			// The error is still surfaced in the pipeline — an empty channel tells the
			// loader that 0 rows were fetched. The log message gives operators
			// visibility into WHY a resource had zero throughput.
			log.Error().Err(err).Str("resource", resource).Msg("Failed to start stream; resource will report 0 rows")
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