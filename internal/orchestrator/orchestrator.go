package orchestrator

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/pipeline"
	"github.com/anubhav-auth/synq/internal/reporter"
	"github.com/anubhav-auth/synq/internal/strategy"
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
	src := adapter.NewPostgresAdapter(cfg.AllowInsecure)
	if err := src.Open(ctx, cfg.SourceDSN); err != nil {
		exitCode = 2
		return fmt.Errorf("failed to open source: %w", err)
	}
	defer src.Close(ctx)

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

	// 3. Introspection & Resource Discovery
	log.Info().Msg("Introspecting schema...")
	allTables, err := src.GetTables(ctx)
	if err != nil {
		exitCode = 5
		return fmt.Errorf("failed to get tables: %w", err)
	}

	// Apply Table Filters
	tableNames := filterTables(allTables, cfg.Tables)
	if len(tableNames) == 0 {
		log.Warn().Msg("No tables matched the filter criteria.")
		return nil
	}
	log.Info().Int("count", len(tableNames)).Msg("Tables selected for migration")

	// 4. Build Resource and Dependency Lists (v2 Data Structures)
	resources := make([]types.Resource, len(tableNames))
	var dependencies []types.Dependency

	for i, name := range tableNames {
		resources[i] = types.Resource{Name: name, Type: "table"}

		// Extract FKs to build dependency graph
		fks, err := src.GetForeignKeys(ctx, name)
		if err != nil {
			return fmt.Errorf("failed to get FKs for table %s: %w", name, err)
		}
		for _, fk := range fks {
			dependencies = append(dependencies, types.Dependency{
				From: name,
				To:   fk.RefTableName,
				Type: "foreign_key",
			})
		}
	}

	// 5. Select and Execute Strategy
	stratName := cfg.Strategies.Dependency
	var strat strategy.DependencyStrategy

	switch stratName {
	case "explicit":
		strat = strategy.NewExplicitOrderStrategy(cfg.ResourceOrder)
	case "auto", "":
		// Auto-selection logic: If dependencies exist, use topological. Otherwise, alphabetical.
		if len(dependencies) > 0 {
			strat, _ = strategy.Get("topological")
			log.Info().Msg("Auto-selected strategy: topological")
		} else {
			strat, _ = strategy.Get("alphabetical")
			log.Info().Msg("Auto-selected strategy: alphabetical")
		}
	default:
		var err error
		strat, err = strategy.Get(stratName)
		if err != nil {
			return fmt.Errorf("invalid dependency strategy: %w", err)
		}
	}

	// Validate and Resolve
	if err := strat.Validate(resources, dependencies); err != nil {
		return fmt.Errorf("strategy validation failed: %w", err)
	}

	migrationOrder, err := strat.Resolve(resources, dependencies)
	if err != nil {
		exitCode = 4
		return fmt.Errorf("dependency resolution failed: %w", err)
	}
	log.Info().Interface("order", migrationOrder).Str("strategy", strat.Name()).Msg("Resolved migration order")

	// 6. Execute Pipeline
	batchPool := types.NewBatchPool()
	transformer := pipeline.NewTransformer(cfg.Mappings, cfg.Workers)

	for _, table := range migrationOrder {
		totalRows, err := src.GetRowCount(ctx, table)
		if err != nil {
			log.Warn().Err(err).Str("table", table).Msg("Failed to get total row count; progress ETA disabled")
			totalRows = -1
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
						Str("eta", etaStr).
						Msg("progress")
				case <-done:
					return
				}
			}
		}()

		// Wait for completion
		err = <-errChan
		close(done)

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

// Helper to filter tables based on Include/Exclude config
func filterTables(allTables []string, filter config.TableFilter) []string {
	var selected []string

	// 1. If Include is not empty, start with only tables matching Include patterns
	if len(filter.Include) > 0 {
		for _, table := range allTables {
			matched := false
			for _, pattern := range filter.Include {
				if match, _ := filepath.Match(pattern, table); match {
					matched = true
					break
				}
			}
			if matched {
				selected = append(selected, table)
			}
		}
	} else {
		// Default to all tables
		selected = allTables
	}

	// 2. Remove tables matching Exclude patterns
	if len(filter.Exclude) > 0 {
		var finalSelection []string
		for _, table := range selected {
			excluded := false
			for _, pattern := range filter.Exclude {
				if match, _ := filepath.Match(pattern, table); match {
					excluded = true
					break
				}
			}
			if !excluded {
				finalSelection = append(finalSelection, table)
			}
		}
		return finalSelection
	}

	return selected
}

func maskDSN(dsn string) string {
	return "[REDACTED]"
}