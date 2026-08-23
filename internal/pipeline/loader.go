// internal/pipeline/loader.go
package pipeline

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
)

type Loader struct {
	dest         adapter.DestinationAdapter
	dlq          *dlq.DLQWriter
	errorLimit   float64
	totalRows    atomic.Int64
	failedRows   atomic.Int64
	skippedRows  atomic.Int64 // rows skipped as already-present during resume catch-up
	workers      int
	writeSem     chan struct{} // Global concurrency limit
	fallbackChan chan *types.GenericBatch
	fallbackWg   sync.WaitGroup
	stateStore   StateStore
	lastPK       atomic.Value // holds interface{} of last successful PK
}

// NewLoader creates a new Loader instance.
func NewLoader(dest adapter.DestinationAdapter, dlq *dlq.DLQWriter, errorLimit float64, workers int, writeSem chan struct{}) *Loader {
	if workers < 1 {
		workers = 1
	}

	// FIX #5: Larger fallback channel buffer to prevent main pipeline blocking
	fallbackBuffer := workers * 4
	if fallbackBuffer < 16 {
		fallbackBuffer = 16
	}

	return &Loader{
		dest:         dest,
		dlq:          dlq,
		errorLimit:   errorLimit,
		workers:      workers,
		writeSem:     writeSem,
		fallbackChan: make(chan *types.GenericBatch, fallbackBuffer),
	}
}

func (l *Loader) SetStateStore(ss StateStore) {
	l.stateStore = ss
}

func (l *Loader) GetStats() (int64, int64) {
	return l.totalRows.Load(), l.failedRows.Load()
}

func (l *Loader) Start(ctx context.Context, input <-chan *types.GenericBatch) <-chan error {
	errCh := make(chan error, l.workers+1)
	var wg sync.WaitGroup

	// FIX #7: Use sync.Once to capture resource name without per-batch mutex contention
	var resourceName string
	var resOnce sync.Once

	// FIX #5: Start multiple fallback workers instead of just one.
	// Scale with the number of main workers, minimum 2.
	fallbackWorkers := l.workers / 2
	if fallbackWorkers < 2 {
		fallbackWorkers = 2
	}
	for i := 0; i < fallbackWorkers; i++ {
		l.fallbackWg.Add(1)
		go func() {
			defer l.fallbackWg.Done()
			l.fallbackWorker(ctx, errCh)
		}()
	}

	// OPTIMIZATION: Parallel workers for high throughput
	for i := 0; i < l.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			batchCount := 0
			for batch := range input {
				// FIX #7: Initialize resource name once using sync.Once (no mutex per batch)
				resOnce.Do(func() {
					resourceName = batch.Resource
				})

				// Handle cancellation
				select {
				case <-ctx.Done():
					types.PutBatch(batch)
					continue
				default:
				}

				failed := false
				if len(batch.Records) > 0 {
					// CONCURRENCY CONTROL: Acquire global write token.
					// AUDIT FIX #5: select on ctx.Done() so a fully-held semaphore
					// cannot deadlock workers under cancellation.
					if l.writeSem != nil {
						select {
						case l.writeSem <- struct{}{}:
						case <-ctx.Done():
							types.PutBatch(batch)
							continue
						}
					}

					result, err := l.dest.WriteBatch(ctx, *batch)

					// Release promptly (explicit, NOT defer — defer in this loop
					// would hold one token per batch until the worker exits).
					if l.writeSem != nil {
						<-l.writeSem
					}

					if err != nil {
						log.Warn().Err(err).Str("resource", batch.Resource).Msg("Batch write failed, queuing for fallback")

						select {
						case l.fallbackChan <- batch:
							failed = true // Mark as failed so we DON'T recycle here
						default:
							log.Error().Str("resource", batch.Resource).Msg("Fallback queue full, dropping batch")
							l.failedRows.Add(int64(len(batch.Records)))
							// AUDIT FIX #7: recycle the dropped batch — it was
							// previously leaked (never returned to the pool).
							types.PutBatch(batch)
						}
					} else {
						l.totalRows.Add(result.RowsWritten)
						l.failedRows.Add(result.RowsFailed)

						// Update last successful PK (from last record in batch)
						if len(batch.Records) > 0 {
							l.advanceLastPK(batch.Records[len(batch.Records)-1].ID)
							// CHECKPOINT EVERY SUCCESSFUL BATCH: the previous
							// every-10-batches checkpoint let committed writes
							// land in the destination beyond the saved lastPK.
							// On resume, those rows were re-read and violated
							// unique constraints. checkpoint() is an in-memory
							// update (disk flush is handled by the flusher), so
							// per-batch cost is negligible.
							l.checkpoint(batch.Resource)
						}
					}
				}

				batchCount++

				if l.checkThreshold() {
					err := fmt.Errorf("error threshold exceeded: %d failed", l.failedRows.Load())
					select {
					case errCh <- err:
					default:
					}
					return // Stop this worker
				}

				// Recycle batch to Global Pool ONLY if it didn't go to fallback
				if !failed {
					types.PutBatch(batch)
				}
			}
		}()
	}

	// Closer goroutine
	go func() {
		wg.Wait()
		close(l.fallbackChan) // Signal fallback workers to wrap up
		l.fallbackWg.Wait()   // Wait for all fallback workers to finish

		// If context was cancelled, ensure we report it
		if ctx.Err() != nil {
			select {
			case errCh <- ctx.Err():
			default:
			}
		}

		// FINAL CHECKPOINT (resourceName set via sync.Once, no mutex needed)
		if resourceName != "" && l.stateStore != nil {
			l.checkpoint(resourceName)
		}

		close(errCh)
	}()

	return errCh
}

// advanceLastPK stores id only if it is greater than the current cursor,
// preventing concurrent out-of-order batch completions from regressing the
// resume checkpoint below rows already committed to the destination.
func (l *Loader) advanceLastPK(id interface{}) {
	cur := l.lastPK.Load()
	if cur == nil || lessPK(cur, id) {
		l.lastPK.Store(id)
	}
}

// lessPK reports whether a < b for comparable PK values. Non-comparable or
// mixed-type values default to true (store), matching the previous behavior.
func lessPK(a, b interface{}) bool {
	switch av := a.(type) {
	case int64:
		switch bv := b.(type) {
		case int64:
			return av < bv
		case float64:
			return float64(av) < bv
		}
	case float64:
		switch bv := b.(type) {
		case float64:
			return av < bv
		case int64:
			return av < float64(bv)
		}
	case string:
		if bv, ok := b.(string); ok {
			return av < bv
		}
	}
	return true
}

func (l *Loader) checkpoint(resource string) {
	if l.stateStore == nil {
		return
	}
	lastPK := l.lastPK.Load()
	if lastPK == nil {
		return
	}

	l.stateStore.UpdateResource(resource, func(rs *types.ResourceState) {
		rs.LastPK = lastPK
		rs.RowsSynced = l.totalRows.Load()
		rs.Status = types.StatusInProgress
	})
}

func (l *Loader) fallbackWorker(ctx context.Context, errCh chan<- error) {
	for batch := range l.fallbackChan {
		if ctx.Err() != nil {
			// If the context is already cancelled (e.g. user SIGTERM, resource done),
			// skip retrying — the writes would fail anyway and just inflate the
			// failedRows counter, potentially triggering the error threshold.
			break
		}
		if err := l.processFallback(ctx, batch); err != nil {
			select {
			case errCh <- err:
			default:
			}
		}
		// Recycle batch after fallback processing is complete
		types.PutBatch(batch)
	}
}

// processFallback handles recovery for a failed batch using micro-batching.
// It chunks the failed batch into smaller segments (e.g., 50 rows) to isolate the error.
func (l *Loader) processFallback(ctx context.Context, batch *types.GenericBatch) error {
	const microBatchSize = 50

	for i := 0; i < len(batch.Records); i += microBatchSize {
		// Handle cancellation during fallback processing
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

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
				// Also check cancellation during row-by-row fallback
				select {
				case <-ctx.Done():
					return ctx.Err()
				default:
				}

				singleRecordBatch := types.GenericBatch{
					Resource: batch.Resource,
					Records:  []types.GenericRecord{record},
				}

				sRes, sErr := l.dest.WriteBatch(ctx, singleRecordBatch)
				if isDuplicateKeyErr(sErr) {
					// IDEMPOTENT RESUME: the row already exists in the
					// destination (committed after the last checkpoint before
					// an interruption). Re-writing it during catch-up is not a
					// failure — skip it instead of poisoning failedRows/DLQ.
					l.skippedRows.Add(1)
					continue
				}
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

					// Re-check threshold during row-by-row
					if l.checkThreshold() {
						return fmt.Errorf("error threshold exceeded during fallback: %d failed", l.failedRows.Load())
					}
				} else if sRes != nil {
					l.totalRows.Add(sRes.RowsWritten)
					l.advanceLastPK(record.ID)
					l.checkpoint(batch.Resource)
				}
			}
		} else if res != nil {
			l.totalRows.Add(res.RowsWritten)
			// RESUME SAFETY: rows committed by the fallback path must be
			// reflected in the checkpoint, otherwise the next run re-reads
			// them and trips unique constraints. The monotonic guard in
			// advanceLastPK makes this safe for out-of-order completions.
			if len(microChunk) > 0 {
				l.advanceLastPK(microChunk[len(microChunk)-1].ID)
				l.checkpoint(batch.Resource)
			}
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

// isDuplicateKeyErr reports whether err is a unique/PK constraint violation.
// During resume catch-up, rows committed after the last checkpoint are
// re-read from the source; writing them again must be treated as an
// idempotent skip, not a pipeline failure.
func isDuplicateKeyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "duplicate entry") ||
		strings.Contains(msg, "e11000 duplicate")
}
