// internal/orchestrator/orchestrator.go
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

	// 1. Initialize Adapters via Registry (v2)
	// We use GetSource and GetDestination which parse the scheme internally.
	src, err := adapter.GetSource(cfg.SourceDSN)
	if err != nil {
		exitCode = 6 // Adapter Error
		return fmt.Errorf("failed to initialize source adapter: %w", err)
	}
	// Note: We might need to pass specific config options like AllowInsecure here
	// currently Registry creates a fresh config. In a full impl, we'd merge cfg.AllowInsecure into options.
	defer src.Close()

	dest, err := adapter.GetDestination(cfg.DestDSN)
	if err != nil {
		exitCode = 6 // Adapter Error
		return fmt.Errorf("failed to initialize destination adapter: %w", err)
	}
	defer dest.Close()

	// 2. Initialize DLQ
	dlqWriter, err := dlq.NewDLQWriter(cfg.DLQPath)
	if err != nil {
		return fmt.Errorf("failed to initialize DLQ: %w", err)
	}
	defer dlqWriter.Close()

	// 3. Introspection & Resource Discovery
	log.Info().Msg("Introspecting schema...")
	resources, err := src.DiscoverResources(ctx)
	if err != nil {
		exitCode = 5
		return fmt.Errorf("failed to discover resources: %w", err)
	}

	// Extract names for filtering
	allTableNames := make([]string, len(resources))
	for i, r := range resources {
		allTableNames[i] = r.Name
	}

	// Apply Table Filters
	selectedNames := filterTables(allTableNames, cfg.Tables)
	if len(selectedNames) == 0 {
		log.Warn().Msg("No tables matched the filter criteria.")
		return nil
	}
	log.Info().Int("count", len(selectedNames)).Msg("Resources selected for migration")

	// Filter resources list to only selected
	var selectedResources []types.Resource
	resourceMap := make(map[string]bool)
	for _, name := range selectedNames {
		resourceMap[name] = true
	}
	for _, r := range resources {
		if resourceMap[r.Name] {
			selectedResources = append(selectedResources, r)
		}
	}

	// 4. Capability Check & Dependency Analysis
	srcCaps := src.Capabilities()
	// destCaps := dest.Capabilities() // Unused variable for now, but used in Configurator

	var dependencies []types.Dependency
	if srcCaps.HasDependencies {
		log.Info().Msg("Source supports dependencies, fetching...")
		allDeps, err := src.GetDependencies(ctx)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to get dependencies, proceeding without ordering")
		} else {
			// Filter dependencies relevant to selected resources
			for _, d := range allDeps {
				if resourceMap[d.From] && resourceMap[d.To] {
					dependencies = append(dependencies, d)
				}
			}
		}
	}

	// 5. Select and Execute Strategy
	stratName := cfg.Strategies.Dependency
	var strat strategy.DependencyStrategy

	switch stratName {
	case "explicit":
		strat = strategy.NewExplicitOrderStrategy(cfg.ResourceOrder)
	case "auto", "":
		// Auto-selection based on capabilities and data
		if len(dependencies) > 0 {
			strat, _ = strategy.Get("topological")
			log.Info().Msg("Auto-selected strategy: topological")
		} else {
			// If source has parallel read capability and no dependencies, we could chose Parallel,
			// but Alphabetical is safer deterministic default.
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
	if err := strat.Validate(selectedResources, dependencies); err != nil {
		return fmt.Errorf("strategy validation failed: %w", err)
	}

	migrationOrder, err := strat.Resolve(selectedResources, dependencies)
	if err != nil {
		exitCode = 4
		return fmt.Errorf("dependency resolution failed: %w", err)
	}
	log.Info().Interface("order", migrationOrder).Str("strategy", strat.Name()).Msg("Resolved migration order")

	// 6. Execute Pipeline
	batchPool := types.NewBatchPool()
	transformer := pipeline.NewTransformer(cfg.Mappings, cfg.Workers)

	for _, resourceName := range migrationOrder {
		// Estimate rows (if supported, otherwise -1)
		// Note: We need to extend SourceAdapter interface or assume capabilities for row counts.
		// For now, we skip precise row count or add it to interface in a future fix.
		totalRows := int64(-1) 
		
		log.Info().Str("resource", resourceName).Msg("Starting resource migration")

		// Construct Pipeline Stages
		fetcher := pipeline.NewFetcher(src, batchPool, cfg.BatchSize)
		loader := pipeline.NewLoader(dest, batchPool, dlqWriter, cfg.ErrorThreshold)

		// Wiring
		dataChan := fetcher.Start(ctx, resourceName)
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
					
					log.Info().
						Str("resource", resourceName).
						Int64("rows", processed).
						Float64("rate", rate).
						Str("elapsed", fmt.Sprintf("%.1fs", duration)).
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
			Name:            resourceName,
			RowsRead:        processed + failed,
			RowsWritten:     processed,
			RowsFailed:      failed,
			DurationSeconds: time.Since(tableStart).Seconds(),
		}
		rep.AddTableStat(stat)

		if err != nil {
			exitCode = 3
			log.Error().Err(err).Str("resource", resourceName).Msg("Migration failed for resource")
			return fmt.Errorf("migration failed for %s: %w", resourceName, err)
		}

		log.Info().
			Str("resource", resourceName).
			Int64("written", processed).
			Int64("failed", failed).
			Msg("Resource migration completed")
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