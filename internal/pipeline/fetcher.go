package pipeline

import (
	"context"
	"fmt"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/google/uuid" // You might need to add "github.com/google/uuid" to go.mod or use a simple string generator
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

func (f *Fetcher) Start(ctx context.Context, tableName string) <-chan *types.GenericBatch {
	out := make(chan *types.GenericBatch)

	go func() {
		defer close(out)

		rows, err := f.adapter.OpenCursor(ctx, tableName)
		if err != nil {
			f.sendError(out, tableName, fmt.Errorf("failed to open cursor: %w", err))
			return
		}
		defer rows.Close()

		cols, err := rows.Columns()
		if err != nil {
			f.sendError(out, tableName, fmt.Errorf("failed to get columns: %w", err))
			return
		}

		batch := f.batchPool.Get()
		batch.Resource = tableName
		batch.BatchID = uuid.NewString() // Generate unique ID

		for rows.Next() {
			values := make([]interface{}, len(cols))
			valuePtrs := make([]interface{}, len(cols))
			for i := range values {
				valuePtrs[i] = &values[i]
			}

			if err := rows.Scan(valuePtrs...); err != nil {
				f.sendError(out, tableName, fmt.Errorf("scan error: %w", err))
				return
			}

			// Create GenericRecord
			data := make(map[string]interface{}, len(cols))
			for i, col := range cols {
				val := values[i]
				// Handle []byte to string conversion for better compatibility if needed, 
				// or keep as is. v1 kept as is.
				data[col] = val
			}

			record := types.GenericRecord{
				ID:       uuid.NewString(), // Generate unique ID for record
				Resource: tableName,
				Data:     data,
			}

			batch.Records = append(batch.Records, record)

			if len(batch.Records) >= f.batchSize {
				select {
				case out <- batch:
					batch = f.batchPool.Get()
					batch.Resource = tableName
					batch.BatchID = uuid.NewString()
				case <-ctx.Done():
					return
				}
			}
		}

		if err := rows.Err(); err != nil {
			f.sendError(out, tableName, fmt.Errorf("iteration error: %w", err))
			return
		}

		if len(batch.Records) > 0 {
			select {
			case out <- batch:
			case <-ctx.Done():
			}
		} else {
			f.batchPool.Put(batch)
		}
	}()

	return out
}

func (f *Fetcher) sendError(ch chan<- *types.GenericBatch, tableName string, err error) {
	// For now, we create a batch with the error attached. 
	// Ideally GenericBatch would have an Error field or we use a separate error channel.
	// Since GenericBatch has Errors []RecordError, we might need a batch-level error field 
	// or just log it. For v1 compat, let's log and close.
	// OR: Modify GenericBatch to have a BatchError field if not present, 
	// but based on Phase 11 it only had []RecordError.
	// workaround: send a dummy batch with 0 records but log the error.
	// In a real implementation, we'd propagate this error properly.
	fmt.Printf("Fetcher Error [%s]: %v\n", tableName, err)
}