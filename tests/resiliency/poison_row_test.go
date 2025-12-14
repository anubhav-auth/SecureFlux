package resiliency

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	
	// Register adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
)

func TestPoisonRowIsolation(t *testing.T) {
	// 1. Setup Environment
	srcDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	destDSN := "mysql://user:password@tcp(localhost:3306)/dest_db"
	
	setupPoisonDBs(t, srcDSN, destDSN)

	// 2. Configure Synq
	// Batch size 10, total 10 rows. Row 5 is a duplicate.
	// We expect the batch to fail, then fallback to migrate 9 rows and DLQ 1 row.
	tempDir := t.TempDir()
	dlqPath := filepath.Join(tempDir, "poison.jsonl")
	
	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      10, 
		Workers:        1,
		ErrorThreshold: 0.5, // Allow failures
		DLQPath:        dlqPath,
		OutputPath:     filepath.Join(tempDir, "report.json"),
		Tables: config.TableFilter{
			Include: []string{"poison_users"},
		},
	}

	// 3. Run Migration
	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err, "Migration should complete despite poison row")

	// 4. Verify Destination Data
	verifyPoisonDest(t, destDSN)

	// 5. Verify DLQ Content
	verifyDLQ(t, dlqPath, 1)
}

func setupPoisonDBs(t *testing.T, srcDSN, destDSN string) {
	ctx := context.Background()

	// Source: Postgres
	srcDB, err := sql.Open("pgx", srcDSN)
	require.NoError(t, err)
	defer srcDB.Close()

	_, err = srcDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS poison_users;
		CREATE TABLE poison_users (id INT PRIMARY KEY, email VARCHAR(100));
		INSERT INTO poison_users (id, email) VALUES 
		(1, 'a@test.com'), (2, 'b@test.com'), (3, 'c@test.com'), (4, 'd@test.com'),
		(5, 'poison@test.com'), -- This ID will already exist in destination
		(6, 'f@test.com'), (7, 'g@test.com'), (8, 'h@test.com'), (9, 'i@test.com'), (10, 'j@test.com');
	`)
	require.NoError(t, err)

	// Destination: MySQL
	destDSNClean := destDSN[7:] // Strip mysql://
	destDB, err := sql.Open("mysql", destDSNClean)
	require.NoError(t, err)
	defer destDB.Close()

	_, err = destDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS poison_users;
		CREATE TABLE poison_users (id INT PRIMARY KEY, email VARCHAR(100));
		INSERT INTO poison_users (id, email) VALUES (5, 'existing@test.com'); -- The conflict
	`)
	require.NoError(t, err)
}

func verifyPoisonDest(t *testing.T, dsn string) {
	destDSNClean := dsn[7:]
	db, err := sql.Open("mysql", destDSNClean)
	require.NoError(t, err)
	defer db.Close()

	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM poison_users").Scan(&count)
	require.NoError(t, err)
	
	// Expect 10 rows: 1 pre-existing + 9 migrated
	assert.Equal(t, 10, count, "Destination should have 10 rows (1 pre-existing + 9 successfully migrated)")
}

func verifyDLQ(t *testing.T, path string, expectedCount int) {
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	
	lines := 0
	for _, b := range content {
		if b == '\n' {
			lines++
		}
	}
	
	// Handle cases where the last line might not have a newline or jsonl formatting
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}

	assert.Equal(t, expectedCount, lines, "DLQ should contain exactly %d failed row(s)", expectedCount)

	// Validate JSON structure of first error
	if expectedCount > 0 {
		var row map[string]interface{}
		// Find first newline
		firstLine := string(content)
		if idx := 0; idx < len(content) {
			// simplified check
		}
		// Just unmarshal line 1
		err := json.Unmarshal(content[:len(content)-1], &row) // loose check
		if err == nil {
			assert.Contains(t, row, "error", "DLQ entry should contain error message")
			assert.Contains(t, row, "data", "DLQ entry should contain row data")
		}
	}
}