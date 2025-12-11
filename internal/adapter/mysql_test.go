package adapter

import (
	"context"
	"testing"
	"time"
)

// TestMySQLAdapter_Integration verifies connection and introspection against a real DB.
// Requires: docker compose up -d
func TestMySQLAdapter_Integration(t *testing.T) {
	// DSN matches docker-compose.yml: user:password@tcp(localhost:3306)/dest_db
	dsn := "user:password@tcp(localhost:3306)/dest_db"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// FIX: Pass 'true' to allow insecure connection
	m := NewMySQLAdapter(true)

	// 1. Test Open & Ping
	t.Run("Connect", func(t *testing.T) {
		err := m.Open(ctx, dsn)
		if err != nil {
			t.Fatalf("Failed to open connection: %v", err)
		}

		err = m.Ping(ctx)
		if err != nil {
			t.Fatalf("Failed to ping database: %v", err)
		}
	})
	defer m.Close(context.Background())

	// 2. Test GetTables (Introspection)
	t.Run("GetTables", func(t *testing.T) {
		tables, err := m.GetTables(ctx)
		if err != nil {
			t.Errorf("GetTables failed: %v", err)
		}
		t.Logf("Found tables: %v", tables)
	})

	// 3. Test Invalid Connection
	t.Run("InvalidConnection", func(t *testing.T) {
		// FIX: Pass 'true' here as well
		badM := NewMySQLAdapter(true)
		// Wrong password
		err := badM.Open(ctx, "user:wrongpassword@tcp(localhost:3306)/dest_db")
		if err == nil {
			if pingErr := badM.Ping(ctx); pingErr == nil {
				t.Error("Expected error for invalid credentials, got nil")
			}
		}
	})
}