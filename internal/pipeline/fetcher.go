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
	batchPool *types.BatchPool
	batchSize int
}

func NewFetcher(source adapter.SourceAdapter, batchPool *types.BatchPool, batchSize int) *Fetcher {
	return &Fetcher{
		source:    source,
		batchPool: batchPool,
		batchSize: batchSize,
	}
}

func (f *Fetcher) Start(ctx context.Context, resource string) <-chan *types.GenericBatch {
	// The adapter now handles the complexity of creating channels and streaming
	// We just forward the channel, or wrap it if we need to do specific error handling/logging here.
	// For Phase 17, we bridge the adapter's channel (by value) to a pointer channel or adjust the interface.
	
	// Note: SourceAdapter.StreamBatches returns <-chan types.GenericBatch (value).
	// Our pipeline currently passes *types.GenericBatch (pointer) for pooling efficiency.
	// We need a small adapter loop here to bridge them.
	
	out := make(chan *types.GenericBatch)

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
			// We get a pointer from our pool to minimize allocations in the pipeline if we were constructing it,
			// but here the adapter constructed it. 
			// To maintain the *GenericBatch pipeline contract:
			
			// 1. Get a pointer wrapper (or use the one from adapter if it returned pointers)
			// Since current SourceAdapter definition returns values, we copy to heap.
			// Ideally, SourceAdapter should return pointers or we accept overhead. 
			// For v2 MVP, we simply take address.
			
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