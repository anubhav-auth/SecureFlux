// internal/orchestrator/orchestrator.go
package orchestrator

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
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

func Run(ctx context.Context, cfg *config.Config) error {
	log.Info().Str("source", maskDSN(cfg.SourceDSN)).Str("dest", maskDSN(cfg.DestDSN)).Msg("Starting Synq Migration")

	rep := reporter.NewReporter(maskDSN(cfg.SourceDSN), maskDSN(cfg.DestDSN), cfg.DLQPath)
	exitCode := 0
	
	// Error handling aggregation for parallel execution
	var errMutex sync.Mutex
	var firstError error

	setError := func(err error, code int) {
		errMutex.Lock()
		defer errMutex.Unlock()
		if firstError == nil {
			firstError = err
			exitCode = code
		}
	}

	defer func() {
		if err := rep.Finalize(cfg.OutputPath, exitCode); err != nil {
			log.Error().Err(err).Msg("Failed to write summary report")
		} else {
			log.Info().Str("path", cfg.OutputPath).Msg("Summary report generated")
		}
	}()

    opts := make(map[string]string)
    if cfg.AllowInsecure {
        opts["allow_insecure"] = "true"
    }

	src, err := adapter.GetSource(cfg.SourceDSN, opts)
	if err != nil {
		exitCode = 6
		return fmt.Errorf("failed to initialize source adapter: %w", err)
	}
	defer src.Close()

	dest, err := adapter.GetDestination(cfg.DestDSN, opts)
	if err != nil {
		exitCode = 6
		return fmt.Errorf("failed to initialize destination adapter: %w", err)
	}
	defer dest.Close()

	// Parse source scheme for type mapping in DDL generation
	srcScheme, _ := adapter.ParseScheme(cfg.SourceDSN)

	dlqWriter, err := dlq.NewDLQWriter(cfg.DLQPath)
	if err != nil {
		return fmt.Errorf("failed to initialize DLQ: %w", err)
	}
	defer dlqWriter.Close()

	// --- Resource Discovery & Filtering ---
	log.Info().Msg("Introspecting schema...")
	resources, err := src.DiscoverResources(ctx)
	if err != nil {
		exitCode = 5
		return fmt.Errorf("failed to discover resources: %w", err)
	}

	allTableNames := make([]string, len(resources))
	for i, r := range resources {
		allTableNames[i] = r.Name
	}

	selectedNames := filterTables(allTableNames, cfg.Tables)
	if len(selectedNames) == 0 {
		log.Warn().Msg("No tables matched the filter criteria.")
		return nil
	}

	resourceMap := make(map[string]bool)
	for _, name := range selectedNames {
		resourceMap[name] = true
	}
	var selectedResources []types.Resource
	for _, r := range resources {
		if resourceMap[r.Name] {
			selectedResources = append(selectedResources, r)
		}
	}

	// --- Strategy & Capability Configuration ---
	pc := pipeline.NewPipelineConfigurator()
	srcCaps := src.Capabilities()
	destCaps := dest.Capabilities()
	
	// Get dependencies if needed
	var dependencies []types.Dependency
	if srcCaps.HasDependencies {
		allDeps, err := src.GetDependencies(ctx)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to get dependencies")
		} else {
			for _, d := range allDeps {
				if resourceMap[d.From] && resourceMap[d.To] {
					dependencies = append(dependencies, d)
				}
			}
		}
	}

	// Configure Pipeline Plan
	plan := pc.Configure(srcCaps, destCaps, cfg)
	
	// Resolve Order (if dependent)
	var migrationOrder []string
	if !plan.ParallelResources {
		stratName := plan.DependencyStrategy
		if cfg.Strategies.Dependency != "" && cfg.Strategies.Dependency != "auto" {
			stratName = cfg.Strategies.Dependency
		}
		
		strat, err := strategy.Get(stratName)
		if err != nil {
			return fmt.Errorf("invalid strategy: %w", err)
		}
		
		migrationOrder, err = strat.Resolve(selectedResources, dependencies)
		if err != nil {
			exitCode = 4
			return fmt.Errorf("dependency resolution failed: %w", err)
		}
		log.Info().Str("strategy", strat.Name()).Int("count", len(migrationOrder)).Msg("Sequential execution plan resolved")
	} else {
		// Parallel: Use discovery order, but we will launch them concurrently
		for _, r := range selectedResources {
			migrationOrder = append(migrationOrder, r.Name)
		}
		log.Info().Msg("Parallel resource migration enabled")
	}

	// --- Execution ---
	// OPTIMIZATION: Initialize Global Batch Pool with configured batch size
	types.InitGlobalBatchPool(cfg.BatchSize)

	// CONCURRENCY CONTROL: Global write semaphore prevents connection explosion (Issue #1)
	writeSem := make(chan struct{}, cfg.Workers)
	
	transformer := pipeline.NewTransformer(cfg.Mappings, cfg.Workers)

	// ExecuteResource function to wrap pipeline logic
	executeResource := func(resourceName string) error {
		log.Info().Str("resource", resourceName).Msg("Starting resource migration")

		// --- Schema Preparation Phase ---
		if cfg.AutoCreateSchema && dest.Capabilities().SupportsSchemaCreation {
			srcSchema, err := src.GetResourceSchema(ctx, resourceName)
            if err != nil {
                return fmt.Errorf("failed to get source schema for %s: %w", resourceName, err)
            }
            if srcSchema == nil || len(srcSchema.Fields) == 0 {
                log.Warn().Str("resource", resourceName).Msg("source is schema-less; skipping auto-create")
            } else {
                srcSchema.SourceSystem = srcScheme
                
                // NEW: Attach matching global dependencies to this schema
                for _, dep := range dependencies {
                    if dep.From == resourceName {
                        srcSchema.ForeignKeys = append(srcSchema.ForeignKeys, dep)
                    }
                }

                // Check if destination already exists and handle drift
                destSchema, err := dest.GetResourceSchema(ctx, resourceName)
                if err == nil && destSchema != nil && len(destSchema.Fields) > 0 {
                    // Table exists, check for drift
                    var missingFields []types.FieldType
                    for name, field := range srcSchema.Fields {
                        if _, exists := destSchema.Fields[name]; !exists {
                            missingFields = append(missingFields, field)
                        }
                    }

                    if len(missingFields) > 0 {
                        log.Info().Str("resource", resourceName).Int("count", len(missingFields)).Msg("Detected schema drift, applying ALTERS")
                        driftSchema := &types.Schema{
                            ResourceName: resourceName,
                            Fields:       make(map[string]types.FieldType),
                        }
                        for _, f := range missingFields {
                            driftSchema.Fields[f.Name] = f
                        }
                        if err := dest.AlterResource(ctx, resourceName, driftSchema); err != nil {
                            return fmt.Errorf("failed to apply schema drift changes for %s: %w", resourceName, err)
                        }
                    }
                } else {
                    // Table does not exist, create it
                    if err := dest.PrepareResource(ctx, resourceName, srcSchema); err != nil {
                        return fmt.Errorf("failed to auto-create schema for %s: %w", resourceName, err)
                    }
                    log.Info().Str("resource", resourceName).Msg("Auto-created destination table")
                }
            }
		} else {
			// Default behavior: validate the table already exists
			if err := dest.ValidateResource(ctx, resourceName, nil); err != nil {
				return err
			}
		}

		// OPTIMIZATION: Buffer size scaled by workers to hide latency (Issue #8)
		fetchBuffer := cfg.Workers * 2
		fetcher := pipeline.NewFetcher(src, cfg.BatchSize, fetchBuffer)
		loader := pipeline.NewLoader(dest, dlqWriter, cfg.ErrorThreshold, cfg.Workers, writeSem)

		dataChan := fetcher.Start(ctx, resourceName)
		transformChan := transformer.Start(ctx, dataChan)
		errChan := loader.Start(ctx, transformChan)

		done := make(chan struct{})
		tableStart := time.Now()

		// Progress Monitor
		go func() {
			if cfg.Quiet {
				return
			}
			ticker := time.NewTicker(2 * time.Second) // Slower tick for parallel logs to reduce noise
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					processed, _ := loader.GetStats()
					log.Info().Str("resource", resourceName).Int64("rows", processed).Msg("progress")
				case <-done:
					return
				}
			}
		}()

		err := <-errChan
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
			log.Error().Err(err).Str("resource", resourceName).Msg("Migration failed for resource")
			return err
		}
		return nil
	}

	if plan.ParallelResources {
		// Parallel Execution
		var wg sync.WaitGroup
		
		// OPTIMIZATION: Dynamic concurrency limit based on configured workers
		concurrency := cfg.Workers
		if concurrency < 1 {
			concurrency = 1
		}
		sem := make(chan struct{}, concurrency) 

		for _, res := range migrationOrder {
			wg.Add(1)
			go func(name string) {
				defer wg.Done()
				sem <- struct{}{} // Acquire
				defer func() { <-sem }() // Release

				if err := executeResource(name); err != nil {
					setError(err, 3)
				}
			}(res)
		}
		wg.Wait()
	} else {
		// Sequential Execution
		for _, res := range migrationOrder {
			if err := executeResource(res); err != nil {
				setError(err, 3)
				// In sequential mode, we abort on failure (v1 behavior)
				return err 
			}
		}
	}

	if firstError != nil {
		return fmt.Errorf("migration finished with errors: %w", firstError)
	}

	log.Info().Msg("Full migration successful")
	return nil
}

func filterTables(allTables []string, filter config.TableFilter) []string {
	var selected []string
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

func maskDSN(dsn string) string { return "[REDACTED]" }