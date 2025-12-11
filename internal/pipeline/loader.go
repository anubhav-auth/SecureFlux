package pipeline

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/types"
)

type Loader struct {
	adapter      adapter.DBAdapter
	batchPool    *types.BatchPool
	dlq          *dlq.DLQWriter
	errorLimit   float64 // Percentage (0.0 - 1.0)
	totalRows    atomic.Int64
	failedRows   atomic.Int64
}

func NewLoader(adapter adapter.DBAdapter, batchPool *types.BatchPool, dlq *dlq.DLQWriter, errorLimit float64) *Loader {
	return &Loader{
		adapter:    adapter,
		batchPool:  batchPool,
		dlq:        dlq,
		errorLimit: errorLimit,
	}
}

// GetStats returns the current total processed rows and failed rows.
func (l *Loader) GetStats() (int64, int64) {
	return l.totalRows.Load(), l.failedRows.Load()
}

func (l *Loader) Start(ctx context.Context, input <-chan *types.Batch) <-chan error {
	errCh := make(chan error, 1)

	go func() {
		defer close(errCh)

		for batch := range input {
			// Check for upstream fetch errors
			if batch.Error != nil {
				errCh <- batch.Error
				return
			}

			if len(batch.Rows) > 0 {
				// Requirement: FR-T03, FR-T04
				err := l.adapter.InsertBatch(ctx, batch)
				if err != nil {
					// Batch failed! Trigger Row-Level Isolation (NFR-R01)
					if fallbackErr := l.processFallback(ctx, batch); fallbackErr != nil {
						errCh <- fallbackErr
						return
					}
				} else {
					// Success
					l.totalRows.Add(int64(len(batch.Rows)))
				}
			}

			// Check Error Threshold (FR-Q04)
			if l.checkThreshold() {
				errCh <- fmt.Errorf("error threshold exceeded: %d failed / %d total", l.failedRows.Load(), l.totalRows.Load())
				return
			}

			l.batchPool.Put(batch)
		}
	}()

	return errCh
}

// processFallback iterates rows individually when a batch fails.
func (l *Loader) processFallback(ctx context.Context, batch *types.Batch) error {
	// Temporary batch of size 1 for single inserts
	singleBatch := &types.Batch{
		TableName: batch.TableName,
		Rows:      make([]types.Row, 1),
	}

	for _, row := range batch.Rows {
		singleBatch.Rows[0] = row

		// Try insert single row
		if err := l.adapter.InsertBatch(ctx, singleBatch); err != nil {
			l.failedRows.Add(1)
			// Write to DLQ (FR-Q01)
			if dlqErr := l.dlq.Write(batch.TableName, row, err); dlqErr != nil {
				fmt.Printf("Warning: Failed to write to DLQ: %v\n", dlqErr)
			}
		} else {
			// Only increment success if it actually worked!
			l.totalRows.Add(1)
		}
	}
	return nil
}

func (l *Loader) checkThreshold() bool {
	total := l.totalRows.Load()
	failed := l.failedRows.Load()
	if total == 0 {
		return false
	}
	rate := float64(failed) / float64(total)
	return rate > l.errorLimit
}