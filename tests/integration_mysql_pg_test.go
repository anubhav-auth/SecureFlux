// tests/integration_mysql_pg_test.go
package tests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	
	// Register Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMySQLToPostgresMigration(t *testing.T) {
	// 1. Setup MySQL Source
	adminMySQL, err := sql.Open("mysql", "root:rootpassword@tcp(localhost:3306)/")
	require.NoError(t, err)
	defer adminMySQL.Close()

	_, err = adminMySQL.Exec("DROP DATABASE IF EXISTS source_mysql_het")
	require.NoError(t, err)
	_, err = adminMySQL.Exec("CREATE DATABASE source_mysql_het")
	require.NoError(t, err)

	// Grant permissions for 'user'
	_, err = adminMySQL.Exec("GRANT ALL PRIVILEGES ON source_mysql_het.* TO 'user'@'%'")
	require.NoError(t, err)

	srcDSN := "user:password@tcp(localhost:3306)/source_mysql_het?parseTime=true"
	srcDB, err := sql.Open("mysql", srcDSN)
	require.NoError(t, err)
	defer srcDB.Close()

	_, err = srcDB.Exec(`
		CREATE TABLE users (
			id INT PRIMARY KEY,
			email VARCHAR(100),
			created_at DATETIME
		)
	`)
	require.NoError(t, err)
	// Insert test data
	_, err = srcDB.Exec("INSERT INTO users VALUES (100, 'mysql_user@test.com', NOW())")
	require.NoError(t, err)

	// 2. Setup Postgres Destination
	adminPG, err := sql.Open("pgx", "postgres://user:password@localhost:5432/postgres?sslmode=disable")
	require.NoError(t, err)
	defer adminPG.Close()

	_, _ = adminPG.Exec("DROP DATABASE IF EXISTS dest_pg_het WITH (FORCE)")
	_, err = adminPG.Exec("CREATE DATABASE dest_pg_het")
	require.NoError(t, err)

	destDSN := "postgres://user:password@localhost:5432/dest_pg_het?sslmode=disable"
	destDB, err := sql.Open("pgx", destDSN)
	require.NoError(t, err)
	defer destDB.Close()

	// Ensure Postgres schema matches (Note: MySQL DATETIME maps to Postgres TIMESTAMP)
	_, err = destDB.Exec(`
		CREATE TABLE users (
			id INTEGER PRIMARY KEY,
			email TEXT,
			created_at TIMESTAMP
		)
	`)
	require.NoError(t, err)

	// 3. Run Migration
	cfg := &config.Config{
		SourceDSN:      "mysql://" + srcDSN,
		DestDSN:        destDSN, // FIX: destDSN already includes "postgres://" scheme
		BatchSize:      10,
		Workers:        1,
		AllowInsecure:  true,
		OutputPath:     "mysql_pg_report.json",
		DLQPath:        "mysql_pg_failures.jsonl",
		Tables:         config.TableFilter{Include: []string{"users"}},
	}

	err = orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// 4. Verify
	var count int
	err = destDB.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	var email string
	err = destDB.QueryRow("SELECT email FROM users WHERE id=100").Scan(&email)
	require.NoError(t, err)
	assert.Equal(t, "mysql_user@test.com", email)
}