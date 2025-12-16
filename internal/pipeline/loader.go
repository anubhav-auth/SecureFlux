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
	batchPool  *types.BatchPool
	dlq        *dlq.DLQWriter
	errorLimit float64
	totalRows  atomic.Int64
	failedRows atomic.Int64
	workers    int // OPTIMIZATION: Added worker count
}

// OPTIMIZATION: Accept workers parameter
func NewLoader(dest adapter.DestinationAdapter, batchPool *types.BatchPool, dlq *dlq.DLQWriter, errorLimit float64, workers int) *Loader {
	if workers < 1 {
		workers = 1
	}
	return &Loader{
		dest:       dest,
		batchPool:  batchPool,
		dlq:        dlq,
		errorLimit: errorLimit,
		workers:    workers,
	}
}

func (l *Loader) GetStats() (int64, int64) {
	return l.totalRows.Load(), l.failedRows.Load()
}

func (l *Loader) Start(ctx context.Context, input <-chan *types.GenericBatch) <-chan error {
	errCh := make(chan error, l.workers) // Buffer for workers
	var wg sync.WaitGroup

	// OPTIMIZATION: Launch multiple worker goroutines to write in parallel.
	// This prevents the Loader from being a bottleneck and utilizes the DB connection pools.
	for i := 0; i < l.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for batch := range input {
				// Stop processing if context is cancelled (e.g., error threshold hit elsewhere)
				select {
				case <-ctx.Done():
					l.batchPool.Put(batch) // Ensure we recycle even if skipping
					continue
				default:
				}

				if len(batch.Records) > 0 {
					result, err := l.dest.WriteBatch(ctx, *batch)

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

				// Recycle batch after writing
				l.batchPool.Put(batch)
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

// processFallback handles row-by-row insertion for a failed batch
func (l *Loader) processFallback(ctx context.Context, batch *types.GenericBatch) error {
	for _, record := range batch.Records {
		singleRecordBatch := types.GenericBatch{
			Resource: batch.Resource,
			Records:  []types.GenericRecord{record},
		}

		res, err := l.dest.WriteBatch(ctx, singleRecordBatch)
		if err != nil || res.RowsFailed > 0 {
			l.failedRows.Add(1)

			if err != nil {
				log.Error().Err(err).Msg("Fallback row write failed")
			}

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