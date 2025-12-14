package compliance

import (
	"context"
	"fmt"
	"testing"
	"time"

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
			
			// 1. Initialize Adapters using the Factory or Constructor
			// Note: In v2 pipeline we use adapter.GetSource, but here we can instantiate directly for testing
			cfg := adapter.AdapterConfig{
				DSN: dsn, 
				Options: map[string]string{"allow_insecure": "true"},
			}

			// We need a helper to create the table first because PG Destination requires schema
			// This is "Test Setup" logic, distinct from the adapter itself
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				return nil, nil, fmt.Errorf("setup connection failed: %w", err)
			}
			defer conn.Close(ctx)

			// Drop and Recreate Table
			_, err = conn.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName))
			if err != nil { return nil, nil, err }
			
			// Create table matching our SampleData structure
			_, err = conn.Exec(ctx, fmt.Sprintf(`
				CREATE TABLE %s (
					id VARCHAR(255) PRIMARY KEY,
					name VARCHAR(255),
					age INT
				)`, tableName))
			if err != nil { return nil, nil, err }

			// 2. Return Connected Adapters
			// Since your registry uses a closure for PG, we can replicate that or call the factory if exported.
			// Assuming NewPostgresSource returns the struct, we wrap connection logic.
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
			// Optional: Drop table after test
		},
		SampleData: []types.GenericRecord{
			{
				ID: "1",
				Data: map[string]interface{}{
					"id":   "1",
					"name": "Alice",
					"age":  int32(30), // PG driver often returns int32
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