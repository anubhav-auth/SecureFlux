package pipeline

import (
	"context"
	"fmt"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type Loader struct {
	adapter   adapter.DBAdapter
	batchPool *types.BatchPool
}

func NewLoader(adapter adapter.DBAdapter, batchPool *types.BatchPool) *Loader {
	return &Loader{
		adapter:   adapter,
		batchPool: batchPool,
	}
}

// Start consumes batches from the input channel and writes them to the destination.
// It returns a channel that will receive an error if the migration fails.
func (l *Loader) Start(ctx context.Context, input <-chan *types.Batch) <-chan error {
	errCh := make(chan error, 1)

	go func() {
		defer close(errCh)

		for batch := range input {
			// 1. Check for upstream errors passed through the channel
			if batch.Error != nil {
				errCh <- batch.Error
				return
			}

			// 2. Perform Bulk Insert
			if len(batch.Rows) > 0 {
				if err := l.adapter.InsertBatch(ctx, batch); err != nil {
					errCh <- fmt.Errorf("loader failed for table %s: %w", batch.TableName, err)
					return // Abort migration on error (MVP behavior)
				}
			}

			// 3. Recycle Batch
			l.batchPool.Put(batch)
		}
	}()

	return errCh
}