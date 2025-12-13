package benchmark

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	
	// Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
	_ "modernc.org/sqlite"
)

func BenchmarkSQLite_Throughput(b *testing.B) {
	// Files
	srcFile := "bench_src.db"
	destFile := "bench_dest.db"
	
	// Cleanup
	defer os.Remove(srcFile)
	defer os.Remove(destFile)
	defer os.Remove("bench_report.json")
	defer os.Remove("bench_failures.jsonl")

	// 1. Setup Source Data (100k rows)
	// We do this ONCE before the benchmark timer reset if possible, 
	// or part of setup. For 'b.N', we usually need repeatable runs.
	// For this specific verification, we'll run a single pass 'Test' style 
	// but timed, or use b.N=1 logic.
	
	rowCount := 100000
	
	setupStart := time.Now()
	fmt.Printf("Seeding %d rows into SQLite source...\n", rowCount)
	
	db, _ := sql.Open("sqlite", srcFile)
	db.Exec("PRAGMA synchronous = OFF") // Speed up seeding
	db.Exec("PRAGMA journal_mode = MEMORY")
	db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT, created_at DATETIME)")
	
	tx, _ := db.Begin()
	stmt, _ := tx.Prepare("INSERT INTO users (id, name, email, created_at) VALUES (?, ?, ?, ?)")
	for i := 1; i <= rowCount; i++ {
		stmt.Exec(i, fmt.Sprintf("User %d", i), fmt.Sprintf("user%d@test.com", i), time.Now())
	}
	stmt.Close()
	tx.Commit()
	db.Close()
	
	fmt.Printf("Seeding complete in %v\n", time.Since(setupStart))

	// 2. Prepare Destination
	destDB, _ := sql.Open("sqlite", destFile)
	destDB.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT, created_at DATETIME)")
	destDB.Close()

	// 3. Configure Synq
	cfg := &config.Config{
		SourceDSN:      "sqlite://" + srcFile,
		DestDSN:        "sqlite://" + destFile,
		BatchSize:      5000,
		Workers:        4,
		Tables:         config.TableFilter{Include: []string{"users"}},
		OutputPath:     "bench_report.json",
		DLQPath:        "bench_failures.jsonl",
		Quiet:          true, // Reduce log noise for benchmark
	}

	// 4. Run Migration
	b.ResetTimer()
	start := time.Now()
	
	// We run it once for the benchmark logic here to measure throughput of this specific dataset
	err := orchestrator.Run(context.Background(), cfg)
	if err != nil {
		b.Fatal(err)
	}
	
	duration := time.Since(start)
	rps := float64(rowCount) / duration.Seconds()
	
	b.ReportMetric(rps, "rows/sec")
	fmt.Printf("Migrated %d rows in %v (%.2f rows/sec)\n", rowCount, duration, rps)
}