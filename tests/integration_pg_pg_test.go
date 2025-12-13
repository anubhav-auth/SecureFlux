// tests/integration_pg_pg_test.go
package tests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	
	// Register Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostgresToPostgresMigration(t *testing.T) {
	// Setup: Connect to the 'postgres' maintenance DB to create a fresh target DB
	adminDSN := "postgres://user:password@localhost:5432/postgres?sslmode=disable"
	adminDB, err := sql.Open("pgx", adminDSN)
	require.NoError(t, err)
	defer adminDB.Close()

	// 1. Create a dedicated destination database (dest_db_pg)
	_, _ = adminDB.Exec("DROP DATABASE IF EXISTS dest_db_pg WITH (FORCE)")
	_, err = adminDB.Exec("CREATE DATABASE dest_db_pg")
	require.NoError(t, err, "Failed to create destination database")

	// DSNs for Source (Existing) and Destination (New)
	sourceDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	destDSN := "postgres://user:password@localhost:5432/dest_db_pg?sslmode=disable"

	ctx := context.Background()

	// 2. Populate Source Data
	srcDB, err := sql.Open("pgx", sourceDSN)
	require.NoError(t, err)
	defer srcDB.Close()

	// Create table and insert data (Schema + Data)
	_, err = srcDB.Exec(`
		DROP TABLE IF EXISTS employees CASCADE;
		CREATE TABLE employees (
			id SERIAL PRIMARY KEY,
			full_name TEXT,
			role VARCHAR(50),
			is_active BOOLEAN,
			created_at TIMESTAMP DEFAULT NOW()
		);
		INSERT INTO employees (full_name, role, is_active) VALUES 
		('Alice Engineer', 'Backend', true),
		('Bob Manager', 'Product', false),
		('Charlie Intern', 'DevOps', true);
	`)
	require.NoError(t, err)

	// 3. Prepare Destination Schema
	destDB, err := sql.Open("pgx", destDSN)
	require.NoError(t, err)
	defer destDB.Close()

	_, err = destDB.Exec(`
		CREATE TABLE employees (
			id SERIAL PRIMARY KEY,
			full_name TEXT,
			role VARCHAR(50),
			is_active BOOLEAN,
			created_at TIMESTAMP DEFAULT NOW()
		);
	`)
	require.NoError(t, err)

	// 4. Configure Synq
	cfg := &config.Config{
		SourceDSN:      sourceDSN,
		DestDSN:        destDSN,
		BatchSize:      10,
		Workers:        1,
		AllowInsecure:  true,
		OutputPath:     "pg_pg_report.json",
		DLQPath:        "pg_pg_failures.jsonl",
		// FIX: Only migrate the table we explicitly set up
		Tables:         config.TableFilter{Include: []string{"employees"}},
	}

	// 5. Run Migration
	err = orchestrator.Run(ctx, cfg)
	require.NoError(t, err, "Migration execution failed")

	// 6. Verify Results
	var count int
	err = destDB.QueryRow("SELECT COUNT(*) FROM employees").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 3, count, "Destination should have 3 rows")

	var role string
	err = destDB.QueryRow("SELECT role FROM employees WHERE full_name = 'Bob Manager'").Scan(&role)
	require.NoError(t, err)
	assert.Equal(t, "Product", role, "Data integrity check failed")
}