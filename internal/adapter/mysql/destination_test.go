// internal/adapter/mysql/destination_test.go
package mysql

import (
	"context"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Integration test requiring Docker
// Run with: go test -v ./internal/adapter/mysql
func TestMySQLDestination_Integration(t *testing.T) {
	// DSN matches docker-compose.yml
	dsn := "user:password@tcp(localhost:3306)/dest_db"
	
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Initialize via Factory (simulating Registry usage)
	cfg := adapter.AdapterConfig{
		DSN: dsn,
		Options: map[string]string{
			"allow_insecure": "true",
		},
	}
	
	dest, err := NewMySQLDestinationFactory(cfg)
	require.NoError(t, err, "Connect failed")
	defer dest.Close()

	// 1. Validate Resource
	t.Run("ValidateResource", func(t *testing.T) {
		// Schema from db_populate.sh uses 'customers'
		err := dest.ValidateResource(ctx, "customers", nil)
		require.NoError(t, err)

		// Check missing table
		err = dest.ValidateResource(ctx, "non_existent_table_xyz", nil)
		assert.Error(t, err)
	})

	// 2. Write Batch
	t.Run("WriteBatch", func(t *testing.T) {
		// Step A: Insert Parent Record (Customer) to satisfy Foreign Key
		// The destination DB is empty after db_populate.sh, so we must add the parent first.
		parentID := 9000
		parentBatch := types.GenericBatch{
			Resource: "customers",
			Records: []types.GenericRecord{
				{
					ID: "cust-9000",
					Data: map[string]interface{}{
						"id":    parentID,
						"name":  "Integration Test User",
						"email": "integration@test.com",
					},
				},
			},
		}
		_, err := dest.WriteBatch(ctx, parentBatch)
		require.NoError(t, err, "Failed to insert parent customer record")

		// Step B: Insert Child Records (Orders)
		batch := types.GenericBatch{
			Resource: "orders", 
			Records: []types.GenericRecord{
				{
					ID: "test-1",
					Data: map[string]interface{}{
						"id":          9001,
						"customer_id": parentID, 
						"total":       50.50,
					},
				},
				{
					ID: "test-2",
					Data: map[string]interface{}{
						"id":          9002,
						"customer_id": parentID,
						"total":       25.25,
					},
				},
			},
		}

		res, err := dest.WriteBatch(ctx, batch)
		require.NoError(t, err)
		assert.Equal(t, int64(2), res.RowsWritten)
		assert.Equal(t, int64(0), res.RowsFailed)
	})
	
	// 3. Capabilities
	t.Run("Capabilities", func(t *testing.T) {
		caps := dest.Capabilities()
		assert.True(t, caps.RequiresSchema)
		assert.True(t, caps.SupportsTransactions)
		assert.True(t, caps.SupportsBulkInsert)
	})
}