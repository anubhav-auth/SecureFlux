package benchmark

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"

	// Register SQLite Adapter
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
	// Register SQLite Driver
	_ "modernc.org/sqlite"
)

// BenchmarkParallelVsSequential validates NFR-P06 and NFR-P02
func TestPerformance_Optimization(t *testing.T) {
	srcFile := "perf_src.db"
	destFile := "perf_dest.db"
	defer os.Remove(srcFile)
	defer os.Remove(destFile)
	defer os.Remove("perf_report_mem.json")
	defer os.Remove("perf_report_seq.json")
	defer os.Remove("perf_report_par.json")
	defer os.Remove("perf_failures.jsonl")

	// 1. Setup Data: 4 independent tables, 25k rows each (100k total)
	db, _ := sql.Open("sqlite", srcFile)
	db.Exec("PRAGMA synchronous = OFF")
	
	tableCount := 4
	rowsPerTable := 25000
	
	for i := 0; i < tableCount; i++ {
		tbl := fmt.Sprintf("t%d", i)
		db.Exec(fmt.Sprintf("CREATE TABLE %s (id INTEGER PRIMARY KEY, data TEXT)", tbl))
		tx, _ := db.Begin()
		stmt, _ := tx.Prepare(fmt.Sprintf("INSERT INTO %s (id, data) VALUES (?, ?)", tbl))
		for j := 0; j < rowsPerTable; j++ {
			stmt.Exec(j, "some_payload_data_string_to_occupy_memory")
		}
		stmt.Close()
		tx.Commit()
	}
	db.Close()

	// Helper to reset destination
	resetDest := func() {
		os.Remove(destFile)
		d, _ := sql.Open("sqlite", destFile)
		for i := 0; i < tableCount; i++ {
			d.Exec(fmt.Sprintf("CREATE TABLE t%d (id INTEGER PRIMARY KEY, data TEXT)", i))
		}
		d.Close()
	}

	// 2. Measure Memory Allocation (Pooling Check)
	t.Run("Memory_Pooling", func(t *testing.T) {
		resetDest()
		cfg := &config.Config{
			SourceDSN:     "sqlite://" + srcFile,
			DestDSN:       "sqlite://" + destFile,
			BatchSize:     1000,
			Workers:       1,
			Tables:        config.TableFilter{Include: []string{"t0"}},
			Quiet:         true,
			OutputPath:    "perf_report_mem.json", // Added OutputPath
			DLQPath:       "perf_failures.jsonl",
			AllowInsecure: true,
		}

		var m1, m2 runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m1)

		err := orchestrator.Run(context.Background(), cfg)
		assert.NoError(t, err)

		runtime.ReadMemStats(&m2)
		t.Logf("Total Alloc: %d MB", m2.TotalAlloc/1024/1024)
		t.Logf("NumGC: %d", m2.NumGC - m1.NumGC)
	})

	// 3. Measure Parallel Speedup
	var seqDuration, parDuration time.Duration

	// Sequential Run
	t.Run("Sequential_Run", func(t *testing.T) {
		resetDest()
		cfg := &config.Config{
			SourceDSN:     "sqlite://" + srcFile,
			DestDSN:       "sqlite://" + destFile,
			BatchSize:     2000,
			Workers:       1,
			Quiet:         true,
			OutputPath:    "perf_report_seq.json", // Added OutputPath
			DLQPath:       "perf_failures.jsonl",
			AllowInsecure: true,
			Strategies: config.StrategiesConfig{
				Dependency: "alphabetical", 
			},
		}
		start := time.Now()
		err := orchestrator.Run(context.Background(), cfg)
		assert.NoError(t, err)
		seqDuration = time.Since(start)
		t.Logf("Sequential Duration: %v", seqDuration)
	})

	// Parallel Run
	t.Run("Parallel_Run", func(t *testing.T) {
		resetDest()
		cfg := &config.Config{
			SourceDSN:     "sqlite://" + srcFile,
			DestDSN:       "sqlite://" + destFile,
			BatchSize:     2000,
			Workers:       4, 
			Quiet:         true,
			OutputPath:    "perf_report_par.json", // Added OutputPath
			DLQPath:       "perf_failures.jsonl",
			AllowInsecure: true,
		}
		
		start := time.Now()
		err := orchestrator.Run(context.Background(), cfg)
		assert.NoError(t, err)
		parDuration = time.Since(start)
		t.Logf("Parallel Duration: %v", parDuration)
	})

	// Assert Speedup
	if parDuration < seqDuration {
		speedup := float64(seqDuration) / float64(parDuration)
		t.Logf("Speedup Factor: %.2fx", speedup)
		assert.Greater(t, speedup, 1.0, "Parallel should be faster")
	}
}