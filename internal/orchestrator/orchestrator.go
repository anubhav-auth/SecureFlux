package orchestrator

import (
	"context"
	"fmt"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/pipeline"
	"github.com/anubhav-auth/synq/internal/reporter"
	"github.com/anubhav-auth/synq/internal/resolver"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
)

// Run executes the full migration workflow based on the provided config.
func Run(ctx context.Context, cfg *config.Config) error {
	log.Info().Str("source", maskDSN(cfg.SourceDSN)).Str("dest", maskDSN(cfg.DestDSN)).Msg("Starting Synq Migration")

	// Initialize Reporter
	rep := reporter.NewReporter(maskDSN(cfg.SourceDSN), maskDSN(cfg.DestDSN), cfg.DLQPath)
	exitCode := 0
	defer func() {
		if err := rep.Finalize(cfg.OutputPath, exitCode); err != nil {
			log.Error().Err(err).Msg("Failed to write summary report")
		} else {
			log.Info().Str("path", cfg.OutputPath).Msg("Summary report generated")
		}
	}()

	// 1. Initialize Adapters
	// FIX 2 APPLIED: Pass AllowInsecure flag to the Source Adapter
	src := adapter.NewPostgresAdapter(cfg.AllowInsecure)
	if err := src.Open(ctx, cfg.SourceDSN); err != nil {
		exitCode = 2
		return fmt.Errorf("failed to open source: %w", err)
	}
	defer src.Close(ctx)

	// FIX 2 APPLIED: Pass AllowInsecure flag to the Destination Adapter (MySQL)
	dest := adapter.NewMySQLAdapter(cfg.AllowInsecure)
	if err := dest.Open(ctx, cfg.DestDSN); err != nil {
		exitCode = 2
		return fmt.Errorf("failed to open destination: %w", err)
	}
	defer dest.Close(ctx)

	// 2. Initialize DLQ
	dlqWriter, err := dlq.NewDLQWriter(cfg.DLQPath)
	if err != nil {
		return fmt.Errorf("failed to initialize DLQ: %w", err)
	}
	defer dlqWriter.Close()

	// 3. Introspection & Dependency Building
	log.Info().Msg("Introspecting schema...")
	tables, err := src.GetTables(ctx)
	if err != nil {
		exitCode = 5
		return fmt.Errorf("failed to get tables: %w", err)
	}

	dependencies := make(map[string][]string)
	for _, table := range tables {
		fks, err := src.GetForeignKeys(ctx, table)
		if err != nil {
			return fmt.Errorf("failed to get FKs for table %s: %w", table, err)
		}
		var deps []string
		for _, fk := range fks {
			deps = append(deps, fk.RefTableName)
		}
		dependencies[table] = deps
	}

	// 4. Resolve Order
	migrationOrder, err := resolver.ResolveOrder(dependencies)
	if err != nil {
		exitCode = 4
		return fmt.Errorf("dependency resolution failed: %w", err)
	}
	log.Info().Interface("order", migrationOrder).Msg("Resolved migration order")

	// 5. Execute Pipeline
	batchPool := types.NewBatchPool()

	// FIX 1 APPLIED: Pass worker count to Transformer
	transformer := pipeline.NewTransformer(cfg.Mappings, cfg.Workers)

	for _, table := range migrationOrder {
        // FIX 3: Get total rows for ETA calculation
		totalRows, err := src.GetRowCount(ctx, table)
		if err != nil {
			log.Warn().Err(err).Str("table", table).Msg("Failed to get total row count; progress ETA disabled")
			totalRows = -1 // Signal to disable ETA
		}

		log.Info().Str("table", table).Int64("total_rows", totalRows).Msg("Starting table migration")

		fetcher := pipeline.NewFetcher(src, batchPool, cfg.BatchSize)
		loader := pipeline.NewLoader(dest, batchPool, dlqWriter, cfg.ErrorThreshold)

		// Pipeline Wiring
		dataChan := fetcher.Start(ctx, table)
		transformChan := transformer.Start(ctx, dataChan)
		errChan := loader.Start(ctx, transformChan)

		// Observability: Progress Monitor
		done := make(chan struct{})
		tableStart := time.Now()

		go func() {
			if cfg.Quiet {
				return
			}
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()

			for {
				select {
				case <-ticker.C:
					processed, _ := loader.GetStats()
					duration := time.Since(tableStart).Seconds()
					var rate float64
					if duration > 0 {
						rate = float64(processed) / duration
					}

                    // FIX 3: Calculate ETA
                    etaStr := "N/A"
                    if totalRows > 0 && rate > 0 {
                        remaining := totalRows - processed
                        if remaining < 0 {
                            remaining = 0
                        }
                        secondsRemaining := float64(remaining) / rate
                        etaStr = time.Duration(secondsRemaining * float64(time.Second)).Round(time.Second).String()
                    }

					log.Info().
						Str("table", table).
						Int64("rows", processed).
						Float64("rate", rate).
						Str("elapsed", fmt.Sprintf("%.1fs", duration)).
                        Str("eta", etaStr). // Added ETA
						Msg("progress")
				case <-done:
					return
				}
			}
		}()

		// Wait for completion
		err := <-errChan
		close(done) // Stop progress monitor

		// Record Stats
		processed, failed := loader.GetStats()
		stat := reporter.TableStat{
			Name:            table,
			RowsRead:        processed + failed, 
			RowsWritten:     processed,
			RowsFailed:      failed,
			DurationSeconds: time.Since(tableStart).Seconds(),
		}
		rep.AddTableStat(stat)

		if err != nil {
			exitCode = 3
			return fmt.Errorf("migration failed for table %s: %w", table, err)
		}

		log.Info().
			Str("table", table).
			Int64("written", processed).
			Int64("failed", failed).
			Msg("Table migration completed")
	}

	log.Info().Msg("Full migration successful")
	return nil
}

func maskDSN(dsn string) string {
	return "[REDACTED]"
}