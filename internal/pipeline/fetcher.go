package pipeline

import (
	"context"
	"fmt"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type Fetcher struct {
	adapter   adapter.DBAdapter
	batchPool *types.BatchPool
	batchSize int
}

func NewFetcher(adapter adapter.DBAdapter, batchPool *types.BatchPool, batchSize int) *Fetcher {
	return &Fetcher{
		adapter:   adapter,
		batchPool: batchPool,
		batchSize: batchSize,
	}
}

// Start initiates the streaming process for a table on a new goroutine.
// Returns a read-only channel of Batches.
func (f *Fetcher) Start(ctx context.Context, tableName string) <-chan *types.Batch {
	out := make(chan *types.Batch) // Unbuffered or small buffer for backpressure [cite: 223]

	go func() {
		defer close(out)

		// 1. Open Cursor 
		rows, err := f.adapter.OpenCursor(ctx, tableName)
		if err != nil {
			f.sendError(out, tableName, fmt.Errorf("failed to open cursor: %w", err))
			return
		}
		defer rows.Close()

		// 2. Get Column Definitions for dynamic scanning
		cols, err := rows.Columns()
		if err != nil {
			f.sendError(out, tableName, fmt.Errorf("failed to get columns: %w", err))
			return
		}

		batch := f.batchPool.Get()
		batch.TableName = tableName

		// 3. Stream Rows
		for rows.Next() {
			// Prepare value holders for scanning
			values := make([]interface{}, len(cols))
			valuePtrs := make([]interface{}, len(cols))
			for i := range values {
				valuePtrs[i] = &values[i]
			}

			if err := rows.Scan(valuePtrs...); err != nil {
				f.sendError(out, tableName, fmt.Errorf("scan error: %w", err))
				return
			}

			// Convert slice to Row map
			rowMap := make(types.Row, len(cols))
			for i, col := range cols {
				val := values[i]
				// For MVP, we pass the raw value. 
				// Complex type handling happens in the Transformer (not implemented yet).
				rowMap[col] = val
			}

			batch.Rows = append(batch.Rows, rowMap)

			// 4. Send Batch if full 
			if len(batch.Rows) >= f.batchSize {
				select {
				case out <- batch:
					// Get fresh batch for next iteration
					batch = f.batchPool.Get()
					batch.TableName = tableName
				case <-ctx.Done():
					return
				}
			}
		}

		// Check for iteration errors
		if err := rows.Err(); err != nil {
			f.sendError(out, tableName, fmt.Errorf("iteration error: %w", err))
			return
		}

		// 5. Send remaining rows (partial batch)
		if len(batch.Rows) > 0 {
			select {
			case out <- batch:
			case <-ctx.Done():
			}
		} else {
			// If batch was empty, return it to pool
			f.batchPool.Put(batch)
		}
	}()

	return out
}

func (f *Fetcher) sendError(ch chan<- *types.Batch, tableName string, err error) {
	// Create a special error batch 
	b := &types.Batch{
		TableName: tableName,
		Error:     err,
	}
	ch <- b
}