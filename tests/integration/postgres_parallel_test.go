package integration

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresParallelReads(t *testing.T) {
	dsn := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer db.Close()

	ctx := context.Background()
	// Create two tables
	tables := []string{"parallel_1", "parallel_2"}
	for _, tbl := range tables {
		db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tbl))
		db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, val TEXT)", tbl))
		for i := 1; i <= 1000; i++ {
			db.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (id, val) VALUES ($1, $2)", tbl), i, fmt.Sprintf("row-%d", i))
		}
	}

	// Use factory to get the source adapter
	src, err := adapter.GetSource(dsn, map[string]string{"allow_insecure": "true"})
	require.NoError(t, err)
	defer src.Close()

	// Start two streams in parallel
	var wg sync.WaitGroup
	wg.Add(2)

	results := make(chan int, 2)

	start := time.Now()
	for _, tbl := range tables {
		go func(name string) {
			defer wg.Done()
			stream, err := src.StreamBatches(ctx, name, 100, nil)
			if err != nil {
				t.Errorf("StreamBatches failed for %s: %v", name, err)
				return
			}
			
			count := 0
			for batch := range stream {
				count += len(batch.Records)
				// Simulate some work
				time.Sleep(10 * time.Millisecond)
			}
			results <- count
		}(tbl)
	}

	wg.Wait()
	close(results)
	duration := time.Since(start)

	assert.Equal(t, 2, len(results))
	for count := range results {
		assert.Equal(t, 1000, count)
	}

	// If it was serial, it would take at least 2 * (10 batches * 10ms) = 200ms
	// With parallel, it should be closer to 100ms.
	// 1000 rows / 100 batchSize = 10 batches. 10 * 10ms = 100ms.
	t.Logf("Parallel read took %v", duration)
}
