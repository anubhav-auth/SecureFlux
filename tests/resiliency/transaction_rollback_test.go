package resiliency

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestTransactionRollback(t *testing.T) {
	// 1. Setup
	srcDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	destDSN := "mysql://user:password@tcp(localhost:3306)/dest_db"
	
	// Create table with a strict constraint on Destination
	setupTransactionDBs(t, srcDSN, destDSN)

	tempDir := t.TempDir()
	
	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      5,  // We have 5 rows. 1 is bad.
		Workers:        1,
		ErrorThreshold: 0.5,
		DLQPath:        filepath.Join(tempDir, "tx_dlq.jsonl"),
		OutputPath:     filepath.Join(tempDir, "tx_report.json"),
		Tables: config.TableFilter{
			Include: []string{"strict_limit"},
		},
		// Enforce use of transactions for this test
		// (Assuming adapter capabilities allow it, which MySQL/PG do)
	}

	// 2. Run Migration
	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// 3. Verify
	// If transaction rolled back correctly, we should have 4 rows.
	// If it didn't, we might have 0 (if aborted) or undefined state.
	// But crucially, since Synq uses fallback, we verify the end state is consistent.
	verifyTxDest(t, destDSN)
}

func setupTransactionDBs(t *testing.T, srcDSN, destDSN string) {
	ctx := context.Background()

	// Source: Postgres (Supports long text)
	srcDB, err := sql.Open("pgx", srcDSN)
	require.NoError(t, err)
	defer srcDB.Close()

	_, err = srcDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS strict_limit;
		CREATE TABLE strict_limit (id INT PRIMARY KEY, code VARCHAR(50));
		INSERT INTO strict_limit (id, code) VALUES 
		(1, 'OK'), 
		(2, 'OK'), 
		(3, 'TOO_LONG_FOR_DESTINATION_TABLE_COLUMN'), -- Row 3 will fail batch
		(4, 'OK'), 
		(5, 'OK');
	`)
	require.NoError(t, err)

	// Destination: MySQL (VARCHAR(5) will truncate or error in strict mode)
	destDSNClean := strings.Replace(destDSN, "mysql://", "", 1)
	if !strings.Contains(destDSNClean, "sql_mode") {
		// Ensure strict mode to force error instead of warning/truncation
		if strings.Contains(destDSNClean, "?") {
			destDSNClean += "&sql_mode=STRICT_ALL_TABLES"
		} else {
			destDSNClean += "?sql_mode=STRICT_ALL_TABLES"
		}
	}
	
	destDB, err := sql.Open("mysql", destDSNClean)
	require.NoError(t, err)
	defer destDB.Close()

	_, err = destDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS strict_limit;
		CREATE TABLE strict_limit (id INT PRIMARY KEY, code VARCHAR(5));
	`)
	require.NoError(t, err)
}

func verifyTxDest(t *testing.T, dsn string) {
	cleanDSN := strings.Replace(dsn, "mysql://", "", 1)
	db, err := sql.Open("mysql", cleanDSN)
	require.NoError(t, err)
	defer db.Close()

	rows, err := db.Query("SELECT id FROM strict_limit ORDER BY id")
	require.NoError(t, err)
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		rows.Scan(&id)
		ids = append(ids, id)
	}

	// We expect ID 3 to be missing, but 1, 2, 4, 5 present.
	// If transaction rollback failed during the batch attempt, we might see duplicates or missing data logic issues.
	// But mostly this confirms the fallback logic worked and saved the valid rows.
	assert.ElementsMatch(t, []int{1, 2, 4, 5}, ids)
}