package integration

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/adapter/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "github.com/go-sql-driver/mysql"
)

func TestMySQLKeysetPagination(t *testing.T) {
	dsn := "root:rootpassword@tcp(localhost:3306)/dest_db?parseTime=true"
	tableName := "pagination_test"

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	defer db.Close()

	ctx := context.Background()
	db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName))
	_, err = db.ExecContext(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id INT PRIMARY KEY,
			val VARCHAR(255)
		)`, tableName))
	require.NoError(t, err)

	// Seed 2500 rows
	fmt.Println("Seeding 2500 rows for MySQL pagination test...")
	for i := 1; i <= 2500; i++ {
		_, err = db.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (id, val) VALUES (?, ?)", tableName), i, fmt.Sprintf("value-%d", i))
		require.NoError(t, err)
	}

	cfg := adapter.AdapterConfig{
		DSN:     dsn,
		Options: map[string]string{"allow_insecure": "true"},
	}

	src, err := mysql.NewMySQLSourceFactory(cfg)
	require.NoError(t, err)
	defer src.Close()

	// Stream with batch size 500
	batchSize := 500
	stream, err := src.StreamBatches(ctx, tableName, batchSize, nil)
	require.NoError(t, err)

	totalRows := 0
	batchCount := 0
	for batch := range stream {
		batchCount++
		totalRows += len(batch.Records)
		assert.LessOrEqual(t, len(batch.Records), batchSize)
		
		// Verify PKs are ordered
		if len(batch.Records) > 0 {
			for j := 1; j < len(batch.Records); j++ {
				prevID := toInt64(batch.Records[j-1].ID)
				currID := toInt64(batch.Records[j].ID)
				assert.True(t, currID > prevID, "Records in batch should be ordered by PK")
			}
		}
	}

	assert.Equal(t, 2500, totalRows, "Should fetch all 2500 rows")
	assert.Equal(t, 5, batchCount, "Should have fetched in exactly 5 batches")
}

func TestMySQLResumeWithKeyset(t *testing.T) {
	dsn := "root:rootpassword@tcp(localhost:3306)/dest_db?parseTime=true"
	tableName := "pagination_resume_test"

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	defer db.Close()

	ctx := context.Background()
	db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName))
	_, err = db.ExecContext(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id INT PRIMARY KEY,
			val VARCHAR(255)
		)`, tableName))
	require.NoError(t, err)

	for i := 1; i <= 100; i++ {
		db.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (id, val) VALUES (?, ?)", tableName), i, fmt.Sprintf("v-%d", i))
	}

	cfg := adapter.AdapterConfig{
		DSN:     dsn,
		Options: map[string]string{"allow_insecure": "true"},
	}
	src, _ := mysql.NewMySQLSourceFactory(cfg)
	defer src.Close()

	// Resume from ID 50
	stream, err := src.StreamBatches(ctx, tableName, 10, 50)
	require.NoError(t, err)

	firstBatch := <-stream
	require.NotNil(t, firstBatch)
	assert.Equal(t, int64(51), toInt64(firstBatch.Records[0].ID), "Should resume from ID 51")

	count := len(firstBatch.Records)
	for b := range stream {
		count += len(b.Records)
	}
	assert.Equal(t, 50, count, "Should have fetched 50 rows (51-100)")
}
