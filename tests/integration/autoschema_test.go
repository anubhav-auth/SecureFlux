// tests/integration/autoschema_test.go
package integration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	// Register Synq Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
)

const (
	autoSchemaSQLiteSrc  = "sqlite://%s/autoschema_src.db"
	autoSchemaSQLiteDest = "sqlite://%s/autoschema_dest.db"
)

// setupAutoSchemaSQLiteSrc creates a source SQLite DB with data but no pre-created dest tables.
func setupAutoSchemaSQLiteSrc(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS auto_test (
		id      INTEGER NOT NULL PRIMARY KEY,
		name    TEXT    NOT NULL,
		score   REAL,
		active  INTEGER NOT NULL
	)`)
	require.NoError(t, err)

	_, err = db.Exec(`DELETE FROM auto_test`)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO auto_test (id, name, score, active) VALUES
		(1, 'Alice', 9.5, 1),
		(2, 'Bob',   7.2, 0),
		(3, 'Carol', 8.8, 1)`)
	require.NoError(t, err)
}

// TestAutoCreateSchema_SQLiteToSQLite verifies that with AutoCreateSchema=true,
// Synq creates the destination table automatically and migrates all rows.
func TestAutoCreateSchema_SQLiteToSQLite(t *testing.T) {
	testDataDir := "./test_data"
	_ = os.MkdirAll(testDataDir, 0755)

	srcPath := filepath.Join(testDataDir, "autoschema_src.db")
	destPath := filepath.Join(testDataDir, "autoschema_dest.db")

	// Clean previous runs
	_ = os.Remove(srcPath)
	_ = os.Remove(destPath)

	setupAutoSchemaSQLiteSrc(t, srcPath)

	srcDSN := fmt.Sprintf(autoSchemaSQLiteSrc, testDataDir)
	destDSN := fmt.Sprintf(autoSchemaSQLiteDest, testDataDir)

	dlqPath := filepath.Join(testDataDir, "autoschema_failures.jsonl")
	reportPath := filepath.Join(testDataDir, "autoschema_report.json")
	_ = os.Remove(dlqPath)
	_ = os.Remove(reportPath)

	cfg := &config.Config{
		SourceDSN:        srcDSN,
		DestDSN:          destDSN,
		BatchSize:        100,
		Workers:          1,
		ErrorThreshold:   0.0,
		DLQPath:          dlqPath,
		OutputPath:       reportPath,
		AllowInsecure:    true,
		AutoCreateSchema: true,
		Tables: config.TableFilter{
			Include: []string{"auto_test"},
		},
		Strategies: config.StrategiesConfig{
			Dependency:  "alphabetical",
			TypeMapping: "auto",
		},
	}

	ctx := context.Background()
	err := orchestrator.Run(ctx, cfg)
	require.NoError(t, err, "Migration with auto-create-schema should succeed")

	// Verify rows were migrated to the destination
	destDB, err := sql.Open("sqlite", destPath)
	require.NoError(t, err)
	defer destDB.Close()

	var count int
	err = destDB.QueryRow(`SELECT COUNT(*) FROM auto_test`).Scan(&count)
	require.NoError(t, err, "Destination table 'auto_test' should exist and be queryable")
	assert.Equal(t, 3, count, "All 3 rows should have been migrated")

	// Verify row data
	var name string
	err = destDB.QueryRow(`SELECT name FROM auto_test WHERE id = 1`).Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "Alice", name)
}

// TestAutoCreateSchema_Idempotency verifies that PrepareResource (CREATE TABLE IF NOT EXISTS)
// doesn't fail when run multiple times — i.e., the DDL statement itself is idempotent.
// We test this by calling PrepareResource directly via a schema-only migration with no data.
func TestAutoCreateSchema_Idempotency(t *testing.T) {
	testDataDir := "./test_data"
	_ = os.MkdirAll(testDataDir, 0755)

	srcPath := filepath.Join(testDataDir, "idem_src.db")
	destPath := filepath.Join(testDataDir, "idem_dest.db")

	_ = os.Remove(srcPath)
	_ = os.Remove(destPath)

	// Create source with schema and data
	setupAutoSchemaSQLiteSrc(t, srcPath)

	srcDSN := fmt.Sprintf("sqlite://%s/idem_src.db", testDataDir)
	destDSN := fmt.Sprintf("sqlite://%s/idem_dest.db", testDataDir)

	dlqPath := filepath.Join(testDataDir, "idem_failures.jsonl")
	reportPath := filepath.Join(testDataDir, "idem_report.json")

	cfg := &config.Config{
		SourceDSN:        srcDSN,
		DestDSN:          destDSN,
		BatchSize:        100,
		Workers:          1,
		ErrorThreshold:   0.0,
		DLQPath:          dlqPath,
		OutputPath:       reportPath,
		AllowInsecure:    true,
		AutoCreateSchema: true,
		Tables: config.TableFilter{
			Include: []string{"auto_test"},
		},
		Strategies: config.StrategiesConfig{
			Dependency:  "alphabetical",
			TypeMapping: "auto",
		},
	}

	ctx := context.Background()

	// First run — creates table and inserts data
	err := orchestrator.Run(ctx, cfg)
	require.NoError(t, err, "First run should succeed")

	// Verify first run loaded data
	destDB, err := sql.Open("sqlite", destPath)
	require.NoError(t, err)
	defer destDB.Close()
	var count int
	err = destDB.QueryRow(`SELECT COUNT(*) FROM auto_test`).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 3, count, "First run: 3 rows expected")

	// Truncate destination data so second run can re-insert without PK conflicts.
	// This isolates the idempotency test to the DDL phase (CREATE TABLE IF NOT EXISTS).
	_, err = destDB.Exec(`DELETE FROM auto_test`)
	require.NoError(t, err)

	// Second run — CREATE TABLE IF NOT EXISTS must not error; then re-inserts data
	err = orchestrator.Run(ctx, cfg)
	require.NoError(t, err, "Second run (idempotency check) should succeed: CREATE TABLE IF NOT EXISTS is safe to call again")

	err = destDB.QueryRow(`SELECT COUNT(*) FROM auto_test`).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 3, count, "Second run: 3 rows expected after truncate+re-insert")
}

// TestAutoCreateSchema_DisabledByDefault verifies that without AutoCreateSchema,
// migration fails when the destination table doesn't exist.
func TestAutoCreateSchema_DisabledByDefault(t *testing.T) {
	testDataDir := "./test_data"
	_ = os.MkdirAll(testDataDir, 0755)

	srcPath := filepath.Join(testDataDir, "noauto_src.db")
	destPath := filepath.Join(testDataDir, "noauto_dest.db")

	_ = os.Remove(srcPath)
	_ = os.Remove(destPath)

	setupAutoSchemaSQLiteSrc(t, srcPath)

	srcDSN := fmt.Sprintf("sqlite://%s/noauto_src.db", testDataDir)
	destDSN := fmt.Sprintf("sqlite://%s/noauto_dest.db", testDataDir)

	dlqPath := filepath.Join(testDataDir, "noauto_failures.jsonl")
	reportPath := filepath.Join(testDataDir, "noauto_report.json")

	cfg := &config.Config{
		SourceDSN:        srcDSN,
		DestDSN:          destDSN,
		BatchSize:        100,
		Workers:          1,
		ErrorThreshold:   0.0,
		DLQPath:          dlqPath,
		OutputPath:       reportPath,
		AllowInsecure:    true,
		AutoCreateSchema: false, // Explicitly disabled — default behavior
		Tables: config.TableFilter{
			Include: []string{"auto_test"},
		},
		Strategies: config.StrategiesConfig{
			Dependency:  "alphabetical",
			TypeMapping: "auto",
		},
	}

	ctx := context.Background()
	err := orchestrator.Run(ctx, cfg)
	require.Error(t, err, "Migration should fail when table does not exist and auto-create is disabled")
	assert.True(t,
		strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "no such table"),
		"Error should indicate missing table, got: %v", err,
	)
}
