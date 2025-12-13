// internal/adapter/postgres/source_test.go
package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Integration test requiring Docker
func TestPostgresSource_Integration(t *testing.T) {
	dsn := os.Getenv("SYNQ_SOURCE_DSN")
	if dsn == "" {
		dsn = "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// FIX: Ensure 'users' table exists for this test to avoid environment dependency errors
	setupConn, err := pgx.Connect(ctx, dsn)
	require.NoError(t, err)
	_, err = setupConn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS users (
			id SERIAL PRIMARY KEY,
			email VARCHAR(255),
			active BOOLEAN
		);
		DELETE FROM users;
		INSERT INTO users (email, active) VALUES ('test@example.com', true);
	`)
	require.NoError(t, err)
	setupConn.Close(ctx)

	src := NewPostgresSource()
	// Enable insecure for local docker testing
	src.allowInsecure = true 

	cfg := adapter.AdapterConfig{DSN: dsn}

	// 1. Connect
	err = src.Connect(ctx, cfg)
	require.NoError(t, err, "Connect failed")
	defer src.Close()

	// 2. Discover Resources
	t.Run("DiscoverResources", func(t *testing.T) {
		resources, err := src.DiscoverResources(ctx)
		require.NoError(t, err)
		assert.NotEmpty(t, resources)
		
		foundUsers := false
		for _, r := range resources {
			if r.Name == "users" {
				foundUsers = true
				break
			}
		}
		assert.True(t, foundUsers, "Should find 'users' table")
	})

	// 3. Schema
	t.Run("GetResourceSchema", func(t *testing.T) {
		schema, err := src.GetResourceSchema(ctx, "users")
		require.NoError(t, err)
		assert.Equal(t, "users", schema.ResourceName)
		
		emailField, ok := schema.Fields["email"]
		require.True(t, ok)
		assert.Equal(t, "email", emailField.Name)
		// data type string depends on postgres version/driver, usually "character varying" or "text"
		assert.Contains(t, emailField.DataType, "char") 
	})

	// 4. Streaming
	t.Run("StreamBatches", func(t *testing.T) {
		stream, err := src.StreamBatches(ctx, "users", 10)
		require.NoError(t, err)

		totalRows := 0
		for batch := range stream {
			totalRows += len(batch.Records)
			if len(batch.Records) > 0 {
				// Verify Data structure
				assert.NotEmpty(t, batch.Records[0].Data["email"])
			}
		}
		assert.True(t, totalRows > 0, "Should have streamed some rows")
	})
}

func TestCapabilities(t *testing.T) {
	src := NewPostgresSource()
	caps := src.Capabilities()
	
	assert.True(t, caps.HasSchema)
	assert.True(t, caps.HasDependencies)
	assert.True(t, caps.SupportsCursors)
}