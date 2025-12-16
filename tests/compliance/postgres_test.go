package compliance

import (
	"context"
	"fmt"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/adapter/postgres"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/jackc/pgx/v5"
)

func TestPostgresAdapter(t *testing.T) {
	// DSN for the docker-compose postgres service
	dsn := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	tableName := "compliance_test"

	suite := &AdapterTestSuite{
		Name:     "Postgres",
		Resource: tableName,
		Setup: func() (adapter.SourceAdapter, adapter.DestinationAdapter, error) {
			ctx := context.Background()
			
			cfg := adapter.AdapterConfig{
				DSN: dsn, 
				Options: map[string]string{"allow_insecure": "true"},
			}

			// Helper: Connect to DB directly to clean/setup test table
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				return nil, nil, fmt.Errorf("setup connection failed: %w", err)
			}
			defer conn.Close(ctx)

			// Drop and Recreate Table
			_, err = conn.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName))
			if err != nil { return nil, nil, err }
			
			_, err = conn.Exec(ctx, fmt.Sprintf(`
				CREATE TABLE %s (
					id VARCHAR(255) PRIMARY KEY,
					name VARCHAR(255),
					age INT
				)`, tableName))
			if err != nil { return nil, nil, err }

			// Instantiate the Source and Destination Adapters
			src := postgres.NewPostgresSource()
			if err := src.Connect(ctx, cfg); err != nil {
				return nil, nil, err
			}

			dest, err := postgres.NewPostgresDestinationFactory(cfg)
			if err != nil {
				src.Close()
				return nil, nil, err
			}

			return src, dest, nil
		},
		Teardown: func() {
			// Optional: Cleanup logic
		},
		SampleData: []types.GenericRecord{
			{
				ID: "1",
				Data: map[string]interface{}{
					"id":   "1",
					"name": "Alice",
					"age":  int32(30), 
				},
			},
			{
				ID: "2",
				Data: map[string]interface{}{
					"id":   "2",
					"name": "Bob",
					"age":  int32(25),
				},
			},
		},
	}

	suite.Run(t)
}