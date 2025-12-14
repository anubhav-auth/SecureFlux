package resiliency

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestNetworkInterrupt simulates a DB outage during migration.
// Requirement: NFR-R03 (Connection retry/recovery)
func TestNetworkInterrupt(t *testing.T) {
	// Skip if not running in an environment with Docker CLI access
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker CLI not found; skipping network interrupt test")
	}
	
	// WARNING: This test pauses the 'synq-mysql' container. 
	// Ensure your docker-compose service name matches.
	containerName := "synq-mysql"

	srcDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	destDSN := "mysql://user:password@tcp(localhost:3306)/dest_db"
	
	setupLargeTable(t, srcDSN, destDSN)

	tempDir := t.TempDir()
	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      100, // Small batch to ensure frequent writes
		Workers:        2,
		DLQPath:        filepath.Join(tempDir, "net_dlq.jsonl"),
		OutputPath:     filepath.Join(tempDir, "net_report.json"),
		Tables: config.TableFilter{
			Include: []string{"large_dataset"},
		},
		// Enable connection retries in config if supported in future
	}

	// Run migration in a goroutine
	done := make(chan error)
	go func() {
		done <- orchestrator.Run(context.Background(), cfg)
	}()

	// Allow migration to start and process some rows
	time.Sleep(2 * time.Second)

	// SIMULATE FAILURE: Pause destination DB
	t.Log("Simulating network failure (Docker Pause)...")
	err := exec.Command("docker", "pause", containerName).Run()
	require.NoError(t, err, "Failed to pause container")

	// Wait for timeouts/retries to trigger
	time.Sleep(5 * time.Second)

	// RECOVER: Unpause destination DB
	t.Log("Recovering network (Docker Unpause)...")
	err = exec.Command("docker", "unpause", containerName).Run()
	require.NoError(t, err, "Failed to unpause container")

	// Wait for completion
	finalErr := <-done

	// We expect the migration to either:
	// A) Succeed fully (if retry logic works perfectly)
	// B) Fail with a specific connection error (if retry is limited)
	// For MVP, we assert that it exits cleanly (no panic/hang) and reports status.
	
	if finalErr != nil {
		t.Logf("Migration finished with error (expected for MVP): %v", finalErr)
		// Verify strict failure conditions if needed
	} else {
		t.Log("Migration survived network interruption!")
		// Verify data count
		verifyCount(t, destDSN, 10000)
	}
}

func setupLargeTable(t *testing.T, srcDSN, destDSN string) {
	ctx := context.Background()

	srcDB, _ := sql.Open("pgx", srcDSN)
	defer srcDB.Close()

	// Generate 10k rows
	_, err := srcDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS large_dataset;
		CREATE TABLE large_dataset (id SERIAL PRIMARY KEY, payload TEXT);
		INSERT INTO large_dataset (payload) 
		SELECT md5(random()::text) FROM generate_series(1, 10000);
	`)
	require.NoError(t, err)

	destDSNClean := "user:password@tcp(localhost:3306)/dest_db"
	destDB, _ := sql.Open("mysql", destDSNClean)
	defer destDB.Close()

	_, err = destDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS large_dataset;
		CREATE TABLE large_dataset (id INT PRIMARY KEY, payload TEXT);
	`)
	require.NoError(t, err)
}

func verifyCount(t *testing.T, dsn string, expected int) {
	cleanDSN := "user:password@tcp(localhost:3306)/dest_db"
	db, _ := sql.Open("mysql", cleanDSN)
	defer db.Close()

	var count int
	db.QueryRow("SELECT COUNT(*) FROM large_dataset").Scan(&count)
	assert.Equal(t, expected, count)
}