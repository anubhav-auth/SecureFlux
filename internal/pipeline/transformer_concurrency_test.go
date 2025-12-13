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
	batchCount := 1000
	rowsPerBatch := 10
	totalRowsExpected := batchCount * rowsPerBatch

	inputCh := make(chan *types.GenericBatch, batchCount)
	
	// Pre-fill input channel to simulate high load
	for i := 0; i < batchCount; i++ {
		records := make([]types.GenericRecord, rowsPerBatch)
		for j := 0; j < rowsPerBatch; j++ {
			records[j] = types.GenericRecord{
				ID: fmt.Sprintf("%d-%d", i, j),
				Data: map[string]interface{}{
					"id":   (i * rowsPerBatch) + j,
					"data": fmt.Sprintf("batch-%d-row-%d", i, j),
				},
			}
		}
		inputCh <- &types.GenericBatch{
			Resource: "stress_table",
			Records:  records,
		}
	}
	close(inputCh)

	// 3. Start Pipeline
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	outputCh := transformer.Start(ctx, inputCh)

	// 4. Consume Output
	var receivedBatches int
	var receivedRows int
	var mu sync.Mutex

	for batch := range outputCh {
		mu.Lock()
		receivedBatches++
		receivedRows += len(batch.Records)
		
		// Verify transformation on the first row of every batch
		if len(batch.Records) > 0 {
			val := batch.Records[0].Data["data"].(string)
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

	workerCounts := []int{1, 4, 8}

	for _, workers := range workerCounts {
		b.Run(fmt.Sprintf("Workers-%d", workers), func(b *testing.B) {
			transformer := NewTransformer(mappings, workers)
			inputCh := make(chan *types.GenericBatch, b.N)
			
			go func() {
				for i := 0; i < b.N; i++ {
					inputCh <- &types.GenericBatch{
						Resource: "bench_table",
						Records: []types.GenericRecord{
							{
								Data: map[string]interface{}{
									"col1": "UPPERCASE", 
									"col2": "lowercase", 
									"ignore": 123,
								},
							},
						},
					}
				}
				close(inputCh)
			}()

			out := transformer.Start(context.Background(), inputCh)
			for range out {
				// drain
			}
		})
	}
}