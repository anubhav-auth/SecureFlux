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
	envs := map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db",
		"sqlite":   "sqlite://./test_data/bench_memory.db",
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

				// 1. Setup Source (Schema + Data)
				srcSeeder := NewStressSeeder(srcDSN)
				srcSeeder.Setup(b)

				// 2. Setup Destination (Schema Only)
				destSeeder := NewStressSeeder(destDSN)
				destSeeder.SetupSchema(b) // <--- CRITICAL FIX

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

				cfg := &config.Config{
					SourceDSN:      srcDSN,
					DestDSN:        destDSN,
					BatchSize:      5000,
					Workers:        4,
					AllowInsecure:  true,
					Mappings:       mappings,
					Tables: config.TableFilter{
						Exclude: []string{"audit_logs"},
					},
					Strategies: config.StrategiesConfig{
						Dependency: "topological",
					},
					DLQPath:    filepath.Join(tempDir, "/dev/null"),
					OutputPath: filepath.Join(tempDir, "report_mem.json"),
				}

				runtime.GC()
				b.ReportAllocs()
				b.StartTimer()

				for i := 0; i < b.N; i++ {
					err := orchestrator.Run(context.Background(), cfg)
					assert.NoError(b, err)
				}
			})
		}
	}
}