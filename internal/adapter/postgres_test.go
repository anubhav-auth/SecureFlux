package adapter

import (
	"context"
	"testing"
	"time"
)

// TestPostgresAdapter_Integration verifies connection and introspection against a real DB.
// Requires: docker compose up -d
func TestPostgresAdapter_Integration(t *testing.T) {
	// DSN matches docker-compose.yml: user:password@localhost:5432/source_db
	dsn := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// FIX: Pass 'true' to allow insecure connection to local Docker container
	p := NewPostgresAdapter(true)

	// 1. Test Open & Ping
	t.Run("Connect", func(t *testing.T) {
		err := p.Open(ctx, dsn)
		if err != nil {
			t.Fatalf("Failed to open connection: %v", err)
		}
		
		err = p.Ping(ctx)
		if err != nil {
			t.Fatalf("Failed to ping database: %v", err)
		}
	})
	defer p.Close(context.Background())

	// 2. Test GetTables (Introspection)
	t.Run("GetTables", func(t *testing.T) {
		// We expect at least the standard public tables or empty if fresh
		// For a robust test, you might create a table here, but for now we just ensure no error
		tables, err := p.GetTables(ctx)
		if err != nil {
			t.Errorf("GetTables failed: %v", err)
		}
		t.Logf("Found tables: %v", tables)
	})

	// 3. Test Invalid Connection
	t.Run("InvalidConnection", func(t *testing.T) {
		// FIX: Pass 'true' here as well to test the connection logic, not the security check
		badP := NewPostgresAdapter(true)
		// Wrong port
		err := badP.Open(ctx, "postgres://user:password@localhost:9999/source_db")
		if err == nil {
			// Note: Open might not fail immediately depending on driver lazy connection,
			// but Ping MUST fail.
			if pingErr := badP.Ping(ctx); pingErr == nil {
				t.Error("Expected error for invalid connection, got nil")
			}
		}
	})
}