package regression

import (
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
)

// BenchmarkV1_Throughput measures rows/sec for a standard migration.
// Run with: go test -bench=. -v ./tests/regression
func BenchmarkV1_Throughput(b *testing.B) {
    // 1. One-time Setup
	SetupV1Schema(b)
	PopulateV1Data(b)

	cfg := &config.Config{
		SourceDSN:      SourceDSN,
		DestDSN:        "mysql://" + DestDSN,
		BatchSize:      2000,
		Workers:        4,
		AllowInsecure:  true,
		Quiet:          true,        // Suppress logs for accurate benchmarking
		DLQPath:        "/dev/null", // IO optimization
		OutputPath:     "/dev/null",
        Strategies: config.StrategiesConfig{
            Dependency: "topological",
        },
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Stop timer to reset destination (simulating clean run)
		b.StopTimer()
        // We reuse the schema/data but must clear destination to avoid Unique Constraint errors
        // on re-runs during the benchmark loop
		resetDestination(b) 
		b.StartTimer()

		err := orchestrator.Run(context.Background(), cfg)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func resetDestination(t testing.TB) {
    // Helper to truncate destination tables quickly
    // Note: Truncate in MySQL with FKs often requires disabling checks
    // We reuse SetupV1Schema for simplicity as it handles drops/creates
    SetupV1Schema(t)
}