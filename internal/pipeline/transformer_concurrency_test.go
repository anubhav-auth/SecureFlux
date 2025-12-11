package pipeline

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

// TestTransformer_WorkerPool_Concurrency stresses the worker pool with
// multiple concurrent batches to ensure no data is lost and no race conditions occur.
func TestTransformer_WorkerPool_Concurrency(t *testing.T) {
	// 1. Setup Config
	// We will use 4 workers and a transformation rule.
	workerCount := 4
	mappings := []config.TableMapping{
		{
			Table: "stress_table",
			Transformations: []config.Transformation{
				{Column: "data", Action: "uppercase"},
			},
		},
	}

	transformer := NewTransformer(mappings, workerCount)

	// 2. Prepare Test Data
	// Send 1000 batches, each with 10 rows.
	batchCount := 1000
	rowsPerBatch := 10
	totalRowsExpected := batchCount * rowsPerBatch

	inputCh := make(chan *types.Batch, batchCount)
	
	// Pre-fill input channel to simulate high load
	for i := 0; i < batchCount; i++ {
		rows := make([]types.Row, rowsPerBatch)
		for j := 0; j < rowsPerBatch; j++ {
			rows[j] = types.Row{
				"id":   (i * rowsPerBatch) + j,
				"data": fmt.Sprintf("batch-%d-row-%d", i, j),
			}
		}
		inputCh <- &types.Batch{
			TableName: "stress_table",
			Rows:      rows,
		}
	}
	close(inputCh)

	// 3. Start Pipeline
	// Use a timeout context to ensure we don't hang if deadlock occurs
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	outputCh := transformer.Start(ctx, inputCh)

	// 4. Consume Output
	var receivedBatches int
	var receivedRows int
	var mu sync.Mutex // Mutex just for safe counter increments if we were parallel consuming (optional here)

	for batch := range outputCh {
		mu.Lock()
		receivedBatches++
		receivedRows += len(batch.Rows)
		
		// Verify transformation on the first row of every batch
		// "batch-0-row-0" -> "BATCH-0-ROW-0"
		if len(batch.Rows) > 0 {
			val := batch.Rows[0]["data"].(string)
			// Simple check: The transformation should have applied
			if val != strings.ToUpper(val) {
				t.Errorf("Transformation failed on batch. Got %s", val)
			}
		}
		mu.Unlock()
	}

	duration := time.Since(start)

	// 5. Assertions
	assert.Equal(t, batchCount, receivedBatches, "Should receive exactly the same number of batches")
	assert.Equal(t, totalRowsExpected, receivedRows, "Should receive exactly the same number of rows")
	
	t.Logf("Processed %d rows across %d batches in %v using %d workers", receivedRows, receivedBatches, duration, workerCount)
}

// BenchmarkTransformer allows us to see the speed difference (run with `go test -bench .`)
func BenchmarkTransformer(b *testing.B) {
	mappings := []config.TableMapping{
		{
			Table: "bench_table",
			Transformations: []config.Transformation{
				{Column: "col1", Action: "lowercase"},
				{Column: "col2", Action: "uppercase"},
			},
		},
	}

	// Compare 1 worker vs 8 workers
	workerCounts := []int{1, 4, 8}

	for _, workers := range workerCounts {
		b.Run(fmt.Sprintf("Workers-%d", workers), func(b *testing.B) {
			transformer := NewTransformer(mappings, workers)
			inputCh := make(chan *types.Batch, b.N)
			
			// Generate input
			go func() {
				for i := 0; i < b.N; i++ {
					inputCh <- &types.Batch{
						TableName: "bench_table",
						Rows: []types.Row{
							{"col1": "UPPERCASE", "col2": "lowercase", "ignore": 123},
						},
					}
				}
				close(inputCh)
			}()

			// Consume output
			out := transformer.Start(context.Background(), inputCh)
			for range out {
				// drain
			}
		})
	}
}