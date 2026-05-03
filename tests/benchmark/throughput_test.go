package benchmark

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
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
	envs := map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db",
		"sqlite":   "sqlite://./test_data/bench_throughput.db?_pragma=mmap_size(0)&_pragma=cache_size(-4000)&_pragma=busy_timeout(5000)",
		"mongodb":  "mongodb://user:password@localhost:27017/test_db?authSource=admin",
	}

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName {
				continue
			}

			testName := fmt.Sprintf("%s_to_%s", srcName, destName)

			b.Run(testName, func(b *testing.B) {
				b.StopTimer()

				srcSeeder := NewStressSeeder(srcDSN)
				srcSeeder.Setup(b)

				destSeeder := NewStressSeeder(destDSN)
				destSeeder.SetupSchema(b)

				// Free memory before starting
				debug.FreeOSMemory()
				runtime.GC()

				tempDir := b.TempDir()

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

				workers := 8
				if srcName == "sqlite" || destName == "sqlite" {
					workers = 1
				}

				cfg := &config.Config{
					SourceDSN:      srcDSN,
					DestDSN:        destDSN,
					BatchSize:      1000,
					Workers:        workers,
					ErrorThreshold: 0.05,
					DLQPath:        "/dev/null", // Optimization: Don't write DLQ to disk during benchmarks
					OutputPath:     filepath.Join(tempDir, fmt.Sprintf("report_%s.json", testName)),
					Mappings:       mappings,
					AllowInsecure:  true,
					Tables: config.TableFilter{
						Include: []string{
							"customer_segments",
							"shipping_providers",
							"products",
							"customers",
							"orders",
							"shipments",
							"order_items",
							"audit_logs",
						},
					},
					Strategies: config.StrategiesConfig{
						Dependency: "topological",
					},
				}

				b.StartTimer()
				b.ReportAllocs() // Important: Report allocations for the table generator

				for i := 0; i < b.N; i++ {
					if i > 0 {
						b.StopTimer()
						destSeeder.SetupSchema(b)
						b.StartTimer()
					}

					err := orchestrator.Run(context.Background(), cfg)
					assert.NoError(b, err)
				}
				b.StopTimer()

				// NEW: Validation Step
				destSeeder.ValidateDataIntegrity(b)

				// Report throughput
				totalRows := ExpectedRowVolume() * int64(b.N)
				b.ReportMetric(float64(totalRows)/b.Elapsed().Seconds(), "rows/sec")
			})
		}
	}
}