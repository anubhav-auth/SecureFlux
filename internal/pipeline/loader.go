// internal/pipeline/loader.go
package pipeline

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
)

type Loader struct {
	dest       adapter.DestinationAdapter
	// OPTIMIZATION: Removed local batchPool to fix panic (Source uses Global Pool)
	dlq        *dlq.DLQWriter
	errorLimit float64
	totalRows  atomic.Int64
	failedRows atomic.Int64
	workers    int
	writeSem   chan struct{} // Global concurrency limit
}

// NewLoader creates a new Loader instance.
// OPTIMIZATION: Added writeSem to strictly limit global concurrent DB writes
func NewLoader(dest adapter.DestinationAdapter, dlq *dlq.DLQWriter, errorLimit float64, workers int, writeSem chan struct{}) *Loader {
	if workers < 1 {
		workers = 1
	}
	return &Loader{
		dest:       dest,
		dlq:        dlq,
		errorLimit: errorLimit,
		workers:    workers,
		writeSem:   writeSem,
	}
}

func (l *Loader) GetStats() (int64, int64) {
	return l.totalRows.Load(), l.failedRows.Load()
}

func (l *Loader) Start(ctx context.Context, input <-chan *types.GenericBatch) <-chan error {
	errCh := make(chan error, l.workers)
	var wg sync.WaitGroup

	// OPTIMIZATION: Parallel workers for high throughput
	for i := 0; i < l.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for batch := range input {
				// Handle cancellation
				select {
				case <-ctx.Done():
					// FIX: Use Global Pool to recycle batch memory
					types.PutBatch(batch)
					continue
				default:
				}

				if len(batch.Records) > 0 {
					// CONCURRENCY CONTROL: Acquire global write token
					if l.writeSem != nil {
						l.writeSem <- struct{}{}
					}

					result, err := l.dest.WriteBatch(ctx, *batch)

					// CONCURRENCY CONTROL: Release global write token
					if l.writeSem != nil {
						<-l.writeSem
					}

					if err != nil {
						log.Error().Err(err).Str("resource", batch.Resource).Msg("WriteBatch failed")

						if fallbackErr := l.processFallback(ctx, batch); fallbackErr != nil {
							// Non-blocking send
							select {
							case errCh <- fallbackErr:
							default:
							}
						}
					} else {
						l.totalRows.Add(result.RowsWritten)
						l.failedRows.Add(result.RowsFailed)
					}
				}

				if l.checkThreshold() {
					err := fmt.Errorf("error threshold exceeded: %d failed", l.failedRows.Load())
					select {
					case errCh <- err:
					default:
					}
				}

				// FIX: Recycle batch to Global Pool
				types.PutBatch(batch)
			}
		}()
	}

	// Closer goroutine
	go func() {
		wg.Wait()
		close(errCh)
	}()

	return errCh
}

// processFallback handles recovery for a failed batch using micro-batching.
// It chunks the failed batch into smaller segments (e.g., 50 rows) to isolate the error.
func (l *Loader) processFallback(ctx context.Context, batch *types.GenericBatch) error {
	const microBatchSize = 50
	
	for i := 0; i < len(batch.Records); i += microBatchSize {
		end := i + microBatchSize
		if end > len(batch.Records) {
			end = len(batch.Records)
		}
		
		microChunk := batch.Records[i:end]
		microBatch := types.GenericBatch{
			Resource: batch.Resource,
			Records:  microChunk,
		}

		res, err := l.dest.WriteBatch(ctx, microBatch)
		
		// If micro-batch fails, we fall back to row-by-row ONLY for this micro-batch
		if err != nil || res.RowsFailed > 0 {
			for _, record := range microChunk {
				singleRecordBatch := types.GenericBatch{
					Resource: batch.Resource,
					Records:  []types.GenericRecord{record},
				}

				sRes, sErr := l.dest.WriteBatch(ctx, singleRecordBatch)
				if sErr != nil || (sRes != nil && sRes.RowsFailed > 0) {
					l.failedRows.Add(1)
					
					rowMap := types.Row(record.Data)
					errToSend := sErr
					if sRes != nil && len(sRes.Errors) > 0 {
						errToSend = sRes.Errors[0]
					}
					if errToSend == nil {
						errToSend = fmt.Errorf("unknown write error during fallback")
					}

					if dlqErr := l.dlq.Write(batch.Resource, rowMap, errToSend); dlqErr != nil {
						log.Warn().Err(dlqErr).Msg("Failed to write to DLQ")
					}
				} else if sRes != nil {
					l.totalRows.Add(sRes.RowsWritten)
				}
			}
		} else if res != nil {
			l.totalRows.Add(res.RowsWritten)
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