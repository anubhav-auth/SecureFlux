package tests

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	
	// Import adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	
	_ "modernc.org/sqlite"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/go-sql-driver/mysql"
	
	"github.com/stretchr/testify/require"
)

func TestSQLite_AllMigrationPaths(t *testing.T) {
	// Setup temporary SQLite Files
	sqliteSrc := "test_src.db"
	sqliteDest := "test_dest.db"
	
	// External DB DSNs (from docker-compose)
	pgDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	mysqlDSN := "user:password@tcp(localhost:3306)/dest_db?parseTime=true" // DSN for MySQL driver
	mysqlSchemeDSN := "mysql://" + mysqlDSN // DSN for Synq Registry

	cleanup := func() {
		os.Remove(sqliteSrc)
		os.Remove(sqliteDest)
		os.Remove("report.json")
		os.Remove("failures.jsonl")
	}
	cleanup()
	defer cleanup()

	// --- Helper Functions ---
	setupSQLite := func(file string, data bool) {
		db, _ := sql.Open("sqlite", file)
		defer db.Close()
		db.Exec("DROP TABLE IF EXISTS users")
		db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)")
		if data {
			db.Exec("INSERT INTO users (id, name) VALUES (1, 'Alice'), (2, 'Bob')")
		}
	}

	setupPostgres := func() {
		db, _ := sql.Open("pgx", pgDSN)
		defer db.Close()
		db.Exec("DROP TABLE IF EXISTS users")
		db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)")
		// Populate for Source use cases
		db.Exec("DELETE FROM users")
		db.Exec("INSERT INTO users (id, name) VALUES (1, 'PG_Alice'), (2, 'PG_Bob')")
	}

	setupMySQL := func() {
		db, _ := sql.Open("mysql", mysqlDSN)
		defer db.Close()
		db.Exec("DROP TABLE IF EXISTS users")
		db.Exec("CREATE TABLE users (id INT PRIMARY KEY, name VARCHAR(255))")
		// Populate for Source use cases
		db.Exec("DELETE FROM users")
		db.Exec("INSERT INTO users (id, name) VALUES (1, 'MySQL_Alice'), (2, 'MySQL_Bob')")
	}

	// ==========================================
	// 1. SQLite as Source
	// ==========================================
	
	t.Run("SQLite -> SQLite", func(t *testing.T) {
		setupSQLite(sqliteSrc, true)
		setupSQLite(sqliteDest, false) // Empty dest

		cfg := &config.Config{
			SourceDSN: "sqlite://" + sqliteSrc,
			DestDSN:   "sqlite://" + sqliteDest,
			BatchSize: 10, Workers: 1,
			Tables: config.TableFilter{Include: []string{"users"}},
			OutputPath: "report.json", DLQPath: "failures.jsonl",
		}
		require.NoError(t, orchestrator.Run(context.Background(), cfg))

		// Verify
		db, _ := sql.Open("sqlite", sqliteDest)
		var count int
		db.QueryRow("SELECT count(*) FROM users").Scan(&count)
		db.Close()
		require.Equal(t, 2, count)
	})

	t.Run("SQLite -> Postgres", func(t *testing.T) {
		setupSQLite(sqliteSrc, true)
		setupPostgres() // Dest (will be overwritten/appended)
		// Truncate PG dest first to ensure clean count
		db, _ := sql.Open("pgx", pgDSN); db.Exec("TRUNCATE TABLE users"); db.Close()

		cfg := &config.Config{
			SourceDSN: "sqlite://" + sqliteSrc,
			DestDSN:   pgDSN,
			BatchSize: 10, Workers: 1, AllowInsecure: true,
			Tables: config.TableFilter{Include: []string{"users"}},
			OutputPath: "report.json", DLQPath: "failures.jsonl",
		}
		require.NoError(t, orchestrator.Run(context.Background(), cfg))

		db, _ = sql.Open("pgx", pgDSN)
		var count int
		db.QueryRow("SELECT count(*) FROM users").Scan(&count)
		db.Close()
		require.Equal(t, 2, count)
	})

	t.Run("SQLite -> MySQL", func(t *testing.T) {
		setupSQLite(sqliteSrc, true)
		setupMySQL()
		// Truncate MySQL dest
		db, _ := sql.Open("mysql", mysqlDSN); db.Exec("TRUNCATE TABLE users"); db.Close()

		cfg := &config.Config{
			SourceDSN: "sqlite://" + sqliteSrc,
			DestDSN:   mysqlSchemeDSN,
			BatchSize: 10, Workers: 1, AllowInsecure: true,
			Tables: config.TableFilter{Include: []string{"users"}},
			OutputPath: "report.json", DLQPath: "failures.jsonl",
		}
		require.NoError(t, orchestrator.Run(context.Background(), cfg))

		db, _ = sql.Open("mysql", mysqlDSN)
		var count int
		db.QueryRow("SELECT count(*) FROM users").Scan(&count)
		db.Close()
		require.Equal(t, 2, count)
	})

	// ==========================================
	// 2. SQLite as Destination
	// ==========================================

	t.Run("Postgres -> SQLite", func(t *testing.T) {
		setupPostgres() // Source (Has PG_Alice, PG_Bob)
		setupSQLite(sqliteDest, false) // Empty Dest

		cfg := &config.Config{
			SourceDSN: pgDSN,
			DestDSN:   "sqlite://" + sqliteDest,
			BatchSize: 10, Workers: 1, AllowInsecure: true,
			Tables: config.TableFilter{Include: []string{"users"}},
			OutputPath: "report.json", DLQPath: "failures.jsonl",
		}
		require.NoError(t, orchestrator.Run(context.Background(), cfg))

		db, _ := sql.Open("sqlite", sqliteDest)
		var name string
		db.QueryRow("SELECT name FROM users WHERE id=1").Scan(&name)
		db.Close()
		require.Equal(t, "PG_Alice", name)
	})

	t.Run("MySQL -> SQLite", func(t *testing.T) {
		setupMySQL() // Source (Has MySQL_Alice, MySQL_Bob)
		setupSQLite(sqliteDest, false) // Empty Dest

		cfg := &config.Config{
			SourceDSN: mysqlSchemeDSN,
			DestDSN:   "sqlite://" + sqliteDest,
			BatchSize: 10, Workers: 1, AllowInsecure: true,
			Tables: config.TableFilter{Include: []string{"users"}},
			OutputPath: "report.json", DLQPath: "failures.jsonl",
		}
		require.NoError(t, orchestrator.Run(context.Background(), cfg))

		db, _ := sql.Open("sqlite", sqliteDest)
		var name string
		db.QueryRow("SELECT name FROM users WHERE id=1").Scan(&name)
		db.Close()
		require.Equal(t, "MySQL_Alice", name)
	})
}