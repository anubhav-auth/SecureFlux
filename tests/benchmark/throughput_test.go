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
	envs := map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db",
		// FIX: Removed WAL mode to prevent shared memory exhaustion in Docker
		"sqlite":   "sqlite://./test_data/bench_throughput.db", 
		"mongodb":  "mongodb://user:password@localhost:27017/test_db?authSource=admin",
	}

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName { continue }

			testName := fmt.Sprintf("%s_to_%s", srcName, destName)

			b.Run(testName, func(b *testing.B) {
				b.StopTimer()

				srcSeeder := NewStressSeeder(srcDSN)
				srcSeeder.Setup(b)

				destSeeder := NewStressSeeder(destDSN)
				destSeeder.SetupSchema(b)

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

				// FIX: Force 1 worker for SQLite to prevent locking errors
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
					DLQPath:        filepath.Join(tempDir, fmt.Sprintf("dlq_%s.jsonl", testName)),
					OutputPath:     filepath.Join(tempDir, fmt.Sprintf("report_%s.json", testName)),
					Mappings:       mappings,
					AllowInsecure:  true,
					Tables: config.TableFilter{
						// FIX: Explicitly include only benchmark tables to ignore artifacts from other tests
						Include: []string{
							"customer_segments",
							"shipping_providers",
							"products",
							"customers",
							"orders",
							"shipments",
							"order_items",
						},
					},
					Strategies: config.StrategiesConfig{
						Dependency: "topological",
					},
				}

				b.StartTimer()
				for i := 0; i < b.N; i++ {
					err := orchestrator.Run(context.Background(), cfg)
					assert.NoError(b, err)
				}
				b.StopTimer()

				totalRows := ExpectedRowVolume() * int64(b.N)
				b.ReportMetric(float64(totalRows)/b.Elapsed().Seconds(), "rows/sec")
			})
		}
	}
}