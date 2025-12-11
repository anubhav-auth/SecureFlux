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
	errorLimit   float64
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

func (l *Loader) GetStats() (int64, int64) {
	return l.totalRows.Load(), l.failedRows.Load()
}

func (l *Loader) Start(ctx context.Context, input <-chan *types.GenericBatch) <-chan error {
	errCh := make(chan error, 1)

	go func() {
		defer close(errCh)

		for batch := range input {
			if len(batch.Records) > 0 {
				// Bridge: Convert GenericBatch to v1 Batch for the legacy adapter
				v1Batch := l.convertToV1Batch(batch)

				err := l.adapter.InsertBatch(ctx, v1Batch)
				if err != nil {
					if fallbackErr := l.processFallback(ctx, batch); fallbackErr != nil {
						errCh <- fallbackErr
						return
					}
				} else {
					l.totalRows.Add(int64(len(batch.Records)))
				}
			}

			if l.checkThreshold() {
				errCh <- fmt.Errorf("error threshold exceeded: %d failed / %d processed", l.failedRows.Load(), l.totalRows.Load()+l.failedRows.Load())
				return
			}

			l.batchPool.Put(batch)
		}
	}()

	return errCh
}

// convertToV1Batch creates a temporary v1 batch wrapper for the adapter
func (l *Loader) convertToV1Batch(gb *types.GenericBatch) *types.Batch {
	rows := make([]types.Row, len(gb.Records))
	for i, r := range gb.Records {
		rows[i] = types.Row(r.Data)
	}
	return &types.Batch{
		TableName: gb.Resource,
		Rows:      rows,
	}
}

func (l *Loader) processFallback(ctx context.Context, batch *types.GenericBatch) error {
	// Iterate individually using the legacy adapter
	for _, record := range batch.Records {
		singleRow := types.Row(record.Data)
		singleBatch := &types.Batch{
			TableName: batch.Resource,
			Rows:      []types.Row{singleRow},
		}

		if err := l.adapter.InsertBatch(ctx, singleBatch); err != nil {
			l.failedRows.Add(1)
			// Pass record.Data as the row to DLQ
			if dlqErr := l.dlq.Write(batch.Resource, singleRow, err); dlqErr != nil {
				fmt.Printf("Warning: Failed to write to DLQ: %v\n", dlqErr)
			}
		} else {
			l.totalRows.Add(1)
		}
	}
	return nil
}

func (l *Loader) checkThreshold() bool {
	success := l.totalRows.Load()
	failed := l.failedRows.Load()
	total := success + failed
	
	if total == 0 {
		return false
	}
	
	rate := float64(failed) / float64(total)
	return rate > l.errorLimit
}