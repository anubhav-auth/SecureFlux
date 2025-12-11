// internal/pipeline/loader.go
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
	dest         adapter.DestinationAdapter
	batchPool    *types.BatchPool
	dlq          *dlq.DLQWriter
	errorLimit   float64
	totalRows    atomic.Int64
	failedRows   atomic.Int64
}

func NewLoader(dest adapter.DestinationAdapter, batchPool *types.BatchPool, dlq *dlq.DLQWriter, errorLimit float64) *Loader {
	return &Loader{
		dest:       dest,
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
				// Universal Adapter Call
				result, err := l.dest.WriteBatch(ctx, *batch)
				
				if err != nil {
					// Batch-level failure (e.g., transaction failed)
					// In v2, WriteBatch handles the attempt. If it returns error, 
					// it implies the whole batch failed or the adapter requires fallback.
					// We can implement retry or fallback here.
					if fallbackErr := l.processFallback(ctx, batch); fallbackErr != nil {
						errCh <- fallbackErr
						return
					}
				} else {
					// Partial success/failure tracking from result
					l.totalRows.Add(result.RowsWritten)
					l.failedRows.Add(result.RowsFailed)
					
					// If WriteBatch handled partial failures internally (not supported by all DBs, 
					// but WriteResult structure implies it), we handle errors here.
					if len(result.Errors) > 0 {
						// Log errors or handle specific logic
						// In MVP v2, usually WriteBatch returns error if transaction failed,
						// so we hit the 'if err != nil' block above.
					}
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

// processFallback handles row-by-row insertion for a failed batch
func (l *Loader) processFallback(ctx context.Context, batch *types.GenericBatch) error {
	// Simple fallback: Try to write 1 record at a time using a micro-batch
	for _, record := range batch.Records {
		singleRecordBatch := types.GenericBatch{
			Resource: batch.Resource,
			Records:  []types.GenericRecord{record},
		}

		res, err := l.dest.WriteBatch(ctx, singleRecordBatch)
		if err != nil || res.RowsFailed > 0 {
			l.failedRows.Add(1)
			
			// Construct v1-compatible row for DLQ (map[string]interface{})
			// The DLQ writer expects types.Row, which is map[string]interface{}
			rowMap := types.Row(record.Data)
			
			errToSend := err
			if len(res.Errors) > 0 {
				errToSend = res.Errors[0]
			}
			if errToSend == nil {
				errToSend = fmt.Errorf("unknown write error")
			}

			if dlqErr := l.dlq.Write(batch.Resource, rowMap, errToSend); dlqErr != nil {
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