package benchmark

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"

	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
)

func BenchmarkFullMeshThroughput(b *testing.B) {
	// Define the matrix of all supported adapters
	envs := map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db",
		// This file path must match where StressSeeder creates the DB
		"sqlite":   "sqlite://./test_data/bench_throughput.db", 
		"mongodb":  "mongodb://user:password@localhost:27017/test_db?authSource=admin",
	}

	// Iterate N x N Matrix
	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			// Skip self-migration for benchmarks (optional, but keeps it focused)
			if srcName == destName { continue }

			testName := fmt.Sprintf("%s_to_%s", srcName, destName)
			
			b.Run(testName, func(b *testing.B) {
				// 1. Setup Phase (Excluded from Timer)
				b.StopTimer()
				
				// Initialize Seeder
				seeder := NewStressSeeder(srcDSN)
				
				// Note: Ideally pass a logger interface, but &testing.T{} satisfies the struct signature 
				// even if logs don't appear in benchmark output.
				seeder.Setup(&testing.T{}) 
				
				// Prepare Configuration
				tempDir := b.TempDir()
				
				// CRITICAL FIX: MongoDB source documents have an '_id' field.
				// SQL destinations (MySQL/Postgres/SQLite) do not have this column in the schema.
				// We must add a transformation rule to DROP '_id' to prevent "column not found" errors.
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
					BatchSize:      5000, // Optimized batch size for throughput
					Workers:        8,    // High concurrency to stress the pipeline
					ErrorThreshold: 0.05,
					DLQPath:        filepath.Join(tempDir, fmt.Sprintf("dlq_%s.jsonl", testName)),
					OutputPath:     filepath.Join(tempDir, fmt.Sprintf("report_%s.json", testName)),
					Mappings:       mappings,
					AllowInsecure:  true,
					// Exclude 'audit_logs' as per the benchmark plan requirements
					Tables: config.TableFilter{
						Exclude: []string{"audit_logs"},
					},
					// Use Topological sort to handle the complex FK relationships
					Strategies: config.StrategiesConfig{
						Dependency: "topological",
					},
				}

				// 2. Execution Phase (Measured)
				b.StartTimer()
				for i := 0; i < b.N; i++ {
					// Run the full migration
					err := orchestrator.Run(context.Background(), cfg)
					assert.NoError(b, err)
				}
				b.StopTimer()

				// 3. Reporting Phase
				// Calculate total rows migrated: 20,151,100 rows per run (excluding audit_logs)
				// audit_logs (100k) is excluded, so approx ~20M rows.
				totalRowsPerRun := int64(20_051_100) 
				totalRowsMoved := totalRowsPerRun * int64(b.N)
				
				b.ReportMetric(float64(totalRowsMoved)/b.Elapsed().Seconds(), "rows/sec")
			})
		}
	}
}