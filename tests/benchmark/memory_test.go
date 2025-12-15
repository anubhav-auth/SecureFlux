package benchmark

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"

	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
)

func BenchmarkFullMeshMemory(b *testing.B) {
	// Define the matrix of all supported adapters
	envs := map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db",
		// Ensure this path matches where StressSeeder creates the file
		"sqlite":   "sqlite://./test_data/bench_memory.db",
		"mongodb":  "mongodb://user:password@localhost:27017/test_db?authSource=admin",
	}

	// Iterate N x N Matrix
	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			// Skip self-migration for benchmarks
			if srcName == destName { continue }

			testName := fmt.Sprintf("%s_to_%s", srcName, destName)

			b.Run(testName, func(b *testing.B) {
				// 1. Setup Phase (Excluded from Timer)
				b.StopTimer()
				
				// Initialize and Run Seeder
				seeder := NewStressSeeder(srcDSN)
				seeder.Setup(&testing.T{}) 
				
				tempDir := b.TempDir()
				
				// CRITICAL FIX: MongoDB source documents have an '_id' field.
				// SQL destinations do not have this column. We must drop it.
				var mappings []config.TableMapping
				if srcName == "mongodb" && destName != "mongodb" {
					tables := []string{"customer_segments", "shipping_providers", "products", "customers", "orders", "shipments", "order_items", "audit_logs"}
					for _, t := range tables {
						mappings = append(mappings, config.TableMapping{
							Table: t,
							Transformations: []config.Transformation{
								{Column: "_id", Action: "drop"},
							},
						})
					}
				}

				cfg := &config.Config{
					SourceDSN:      srcDSN,
					DestDSN:        destDSN,
					BatchSize:      5000,
					Workers:        4, // Standard concurrency for stable memory profiling
					AllowInsecure:  true,
					Mappings:       mappings,
					// Exclude 'audit_logs' as per the benchmark plan
					Tables: config.TableFilter{
						Exclude: []string{"audit_logs"},
					},
					Strategies: config.StrategiesConfig{
						Dependency: "topological",
					},
					// Disable DLQ output to avoid disk I/O noise in memory stats
					DLQPath:    filepath.Join(tempDir, "/dev/null"), 
					OutputPath: filepath.Join(tempDir, "report_mem.json"),
				}

				// Force GC before start to get a clean baseline
				runtime.GC()
				
				// 2. Execution Phase (Measured)
				b.ReportAllocs() // Key: Tracks Bytes/Op and Allocs/Op
				b.StartTimer()
				
				for i := 0; i < b.N; i++ {
					err := orchestrator.Run(context.Background(), cfg)
					assert.NoError(b, err)
				}
			})
		}
	}
}