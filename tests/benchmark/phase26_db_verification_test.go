package benchmark

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	// Register Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"

	// Drivers
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// TestAllAdapters_MemoryOptimization verifies that ALL sources use memory pooling.
// Requires: docker compose up -d
func TestAllAdapters_MemoryOptimization(t *testing.T) {
	// Common Destination (Sink)
	destFile := "perf_dump.db"
	destDSN := "sqlite://" + destFile
	
	setupDest := func() {
		os.Remove(destFile) // Clean start
		db, _ := sql.Open("sqlite", destFile)
		db.Exec("DROP TABLE IF EXISTS perf_table")
		// Generic table structure to accept data from any source
		// Added _id for MongoDB compatibility
		db.Exec("CREATE TABLE perf_table (id TEXT, data TEXT, _id TEXT)")
		db.Close()
	}

	// -------------------------------------------------------------------------
	// 1. PostgreSQL Benchmark
	// -------------------------------------------------------------------------
	t.Run("Postgres_Source", func(t *testing.T) {
		setupDest()
		srcDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
		
		db, err := sql.Open("pgx", srcDSN)
		if err != nil { t.Skip("Postgres unavailable") }
		if err := db.Ping(); err != nil { t.Skip("Postgres unavailable") }
		
		// Seed 10k rows
		_, err = db.Exec(`
			DROP TABLE IF EXISTS perf_table;
			CREATE TABLE perf_table (id TEXT, data TEXT);
			INSERT INTO perf_table (id, data)
			SELECT 'id-' || generate_series(1, 10000), 'payload-' || generate_series(1, 10000);
		`)
		require.NoError(t, err)
		db.Close()

		runBenchmark(t, srcDSN, destDSN, "pg_report.json")
	})

	// -------------------------------------------------------------------------
	// 2. MySQL Benchmark
	// -------------------------------------------------------------------------
	t.Run("MySQL_Source", func(t *testing.T) {
		setupDest()
		srcDSN := "user:password@tcp(localhost:3306)/dest_db?parseTime=true" // Using dest_db container as source

		db, err := sql.Open("mysql", srcDSN)
		if err != nil { t.Skip("MySQL unavailable") }
		if err := db.Ping(); err != nil { t.Skip("MySQL unavailable") }

		// Seed 10k rows
		db.Exec("DROP TABLE IF EXISTS perf_table")
		db.Exec("CREATE TABLE perf_table (id VARCHAR(255), data TEXT)")
		tx, _ := db.Begin()
		stmt, _ := tx.Prepare("INSERT INTO perf_table VALUES (?, ?)")
		for i := 0; i < 5000; i++ { // MySQL insert is slower in loop, 5k is enough to see allocs
			stmt.Exec(fmt.Sprintf("id-%d", i), "payload-data")
		}
		stmt.Close()
		tx.Commit()
		db.Close()

		// Run with scheme
		runBenchmark(t, "mysql://"+srcDSN, destDSN, "mysql_report.json")
	})

	// -------------------------------------------------------------------------
	// 3. MongoDB Benchmark
	// -------------------------------------------------------------------------
	t.Run("MongoDB_Source", func(t *testing.T) {
		setupDest()
		// Mongo DSN (root user uses admin db for auth)
		srcDSN := "mongodb://user:password@localhost:27017/source_db?authSource=admin"

		// Connect and Seed
		ctx := context.Background()
		client, err := mongo.Connect(ctx, options.Client().ApplyURI(srcDSN))
		if err != nil { t.Skip("MongoDB unavailable") }
		
		err = client.Ping(ctx, nil)
		if err != nil { t.Skip("MongoDB unavailable") }

		coll := client.Database("source_db").Collection("perf_table")
		coll.Drop(ctx)

		// Bulk Insert 10k documents
		var docs []interface{}
		for i := 0; i < 10000; i++ {
			docs = append(docs, bson.D{
				{Key: "id", Value: fmt.Sprintf("id-%d", i)},
				{Key: "data", Value: "payload-data"},
			})
		}
		_, err = coll.InsertMany(ctx, docs)
		require.NoError(t, err)
		client.Disconnect(ctx)

		runBenchmark(t, srcDSN, destDSN, "mongo_report.json")
	})

	// -------------------------------------------------------------------------
	// 4. SQLite Benchmark
	// -------------------------------------------------------------------------
	t.Run("SQLite_Source", func(t *testing.T) {
		setupDest()
		srcFile := "perf_src_sqlite.db"
		srcDSN := "sqlite://" + srcFile
		defer os.Remove(srcFile) // Cleanup source file

		// Create Source DB and Table
		db, err := sql.Open("sqlite", srcFile)
		require.NoError(t, err)
		
		_, err = db.Exec("CREATE TABLE perf_table (id TEXT, data TEXT)")
		require.NoError(t, err)

		// Seed 10k rows
		tx, _ := db.Begin()
		stmt, _ := tx.Prepare("INSERT INTO perf_table (id, data) VALUES (?, ?)")
		for i := 0; i < 10000; i++ {
			stmt.Exec(fmt.Sprintf("id-%d", i), "payload-data")
		}
		stmt.Close()
		tx.Commit()
		db.Close()

		runBenchmark(t, srcDSN, destDSN, "sqlite_report.json")
	})
}

// Helper to run orchestrator and measure memory
func runBenchmark(t *testing.T, srcDSN, destDSN, reportFile string) {
	cfg := &config.Config{
		SourceDSN:     srcDSN,
		DestDSN:       destDSN,
		BatchSize:     2000,
		Workers:       1,
		Tables:        config.TableFilter{Include: []string{"perf_table"}},
		Quiet:         true,
		AllowInsecure: true,
		OutputPath:    reportFile,
		DLQPath:       "perf_dlq.jsonl",
	}

	var m1, m2 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m1)

	err := orchestrator.Run(context.Background(), cfg)
	assert.NoError(t, err)

	runtime.ReadMemStats(&m2)
	
	// Logging for verification
	totalAllocMB := m2.TotalAlloc / 1024 / 1024
	numGC := m2.NumGC - m1.NumGC
	
	t.Logf("[%s] Total Alloc: %d MB", srcDSN, totalAllocMB)
	t.Logf("[%s] NumGC: %d", srcDSN, numGC)

	// Threshold Assertion
	if totalAllocMB > 200 {
		t.Errorf("Memory allocation too high (%d MB), pooling might be failing", totalAllocMB)
	}
}