// internal/adapter/postgres/destination_test.go
package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresDestination_Integration requires the postgres service from docker-compose
func TestPostgresDestination_Integration(t *testing.T) {
	// Matches docker-compose.yml configuration
	dsn := "postgres://user:password@localhost:5432/source_db?sslmode=disable"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. Setup Test Table
	conn, err := pgx.Connect(ctx, dsn)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS integration_dest_test (
			id SERIAL PRIMARY KEY,
			username TEXT,
			score INTEGER
		);
		TRUNCATE TABLE integration_dest_test;
	`)
	require.NoError(t, err)
	conn.Close(ctx)

	// 2. Initialize Adapter via Factory
	cfg := adapter.AdapterConfig{
		DSN: dsn,
		Options: map[string]string{
			"allow_insecure": "true",
		},
	}
	dest, err := NewPostgresDestinationFactory(cfg)
	require.NoError(t, err, "Failed to connect to Postgres destination")
	defer dest.Close()

	// 3. Test ValidateResource
	t.Run("ValidateResource", func(t *testing.T) {
		err := dest.ValidateResource(ctx, "integration_dest_test", nil)
		assert.NoError(t, err)

		err = dest.ValidateResource(ctx, "non_existent_table", nil)
		assert.Error(t, err)
	})

	// 4. Test WriteBatch (Bulk Insert)
	t.Run("WriteBatch", func(t *testing.T) {
		batch := types.GenericBatch{
			Resource: "integration_dest_test",
			Records: []types.GenericRecord{
				{
					ID: "1",
					Data: map[string]interface{}{
						"username": "alice",
						"score":    100,
					},
				},
				{
					ID: "2",
					Data: map[string]interface{}{
						"username": "bob",
						"score":    95,
					},
				},
			},
		}

		result, err := dest.WriteBatch(ctx, batch)
		require.NoError(t, err)
		assert.Equal(t, int64(2), result.RowsWritten)
		assert.Equal(t, int64(0), result.RowsFailed)

		// Verification: Check data in DB
		checkConn, _ := pgx.Connect(ctx, dsn)
		defer checkConn.Close(ctx)
		
		var count int
		err = checkConn.QueryRow(ctx, "SELECT COUNT(*) FROM integration_dest_test").Scan(&count)
		assert.NoError(t, err)
		assert.Equal(t, 2, count)
	})

	// 5. Test Transaction Rollback
	t.Run("TransactionRollback", func(t *testing.T) {
		// Create a batch that will fail (string into integer column)
		badBatch := types.GenericBatch{
			Resource: "integration_dest_test",
			Records: []types.GenericRecord{
				{Data: map[string]interface{}{"username": "charlie", "score": 50}},
				{Data: map[string]interface{}{"username": "dave", "score": "not-a-number"}}, // Should fail entire batch
			},
		}

		result, err := dest.WriteBatch(ctx, badBatch)
		assert.Error(t, err)
		assert.Equal(t, int64(0), result.RowsWritten)
		assert.Equal(t, int64(2), result.RowsFailed)

		// Verify "charlie" was NOT inserted due to rollback
		checkConn, _ := pgx.Connect(ctx, dsn)
		defer checkConn.Close(ctx)
		var count int
		checkConn.QueryRow(ctx, "SELECT COUNT(*) FROM integration_dest_test WHERE username='charlie'").Scan(&count)
		assert.Equal(t, 0, count, "Transaction should have rolled back valid row")
	})
}