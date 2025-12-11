package adapter

import (
	"context"
	"strings"
	"testing"
)

func TestPostgresAdapter_SecurityEnforcement(t *testing.T) {
	// DSN with SSL disabled
	insecureDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	ctx := context.Background()

	t.Run("Reject Insecure Default", func(t *testing.T) {
		// 1. Initialize with allowInsecure = false (default)
		p := NewPostgresAdapter(false)

		// 2. Attempt to open connection
		err := p.Open(ctx, insecureDSN)

		// 3. Verify it failed with the specific error
		if err == nil {
			t.Fatal("Expected error for insecure DSN, got nil")
		}
		if !strings.Contains(err.Error(), "insecure connection (sslmode=disable) rejected") {
			t.Errorf("Expected rejection error, got: %v", err)
		}
	})

	t.Run("Allow Insecure With Flag", func(t *testing.T) {
		// 1. Initialize with allowInsecure = true
		p := NewPostgresAdapter(true)

		// 2. Attempt to open connection
		// Note: This might still fail if the DB isn't running (dial tcp...),
		// but it should NOT fail with the security rejection message.
		err := p.Open(ctx, insecureDSN)

		if err != nil && strings.Contains(err.Error(), "insecure connection (sslmode=disable) rejected") {
			t.Errorf("Should have allowed insecure connection, but got rejection: %v", err)
		}
	})
}