// internal/orchestrator/orchestrator.go
package orchestrator


import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/dsn"
	"github.com/anubhav-auth/synq/internal/pipeline"
	"github.com/anubhav-auth/synq/internal/reporter"
	"github.com/anubhav-auth/synq/internal/strategy"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/errgroup"
)
// Tuning bounds for parallel resource execution (AUDIT #31: previously magic numbers).
const (
	minResourceConcurrency = 1   // floor for cfg.Workers
	maxResourceConcurrency = 10  // cap to prevent source connection explosion
	minWriteLimit          = 20  // floor for global destination-write semaphore
	writePerWorkerFactor   = 3   // writes allowed per resource worker
	fetchBufferPerWorker   = 2   // buffered batches ahead of the transformer per worker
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

	// State Management
	stateStore := pipeline.NewFileStateStore(cfg.CheckpointPath)

	// FIX: Eagerly load existing checkpoint so SnapshotResource can see
	// previously-saved state during resume.
	if _, err := stateStore.Load(); err != nil {
		return fmt.Errorf("failed to load checkpoint: %w", err)
	}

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

	selectedNames := config.FilterTables(allTableNames, cfg.Tables)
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

	// FIX #1: Start the background state store flusher
	stateStore.StartFlusher()
	defer stateStore.StopFlusher()

	// --- Pre-flight Schema Preparation ---
	log.Info().Msg("Preparing destination schemas...")

	// FIX #8: Schema preparation helper function
	prepareSchema := func(prepCtx context.Context, resName string) error {
		if cfg.AutoCreateSchema && dest.Capabilities().SupportsSchemaCreation {
			srcSchema, err := src.GetResourceSchema(prepCtx, resName)
			if err != nil {
				return fmt.Errorf("failed to get source schema for %s: %w", resName, err)
			}
			if srcSchema == nil || len(srcSchema.Fields) == 0 {
				log.Warn().Str("resource", resName).Msg("source is schema-less; skipping auto-create")
				return nil
			}
			srcSchema.SourceSystem = srcScheme
			
			// Attach matching global dependencies to this schema
			for _, dep := range dependencies {
				if dep.From == resName {
					srcSchema.ForeignKeys = append(srcSchema.ForeignKeys, dep)
				}
			}

			// Check if destination already exists and handle drift
			destSchema, err := dest.GetResourceSchema(prepCtx, resName)
			if err == nil && destSchema != nil && len(destSchema.Fields) > 0 {
				// Table exists, check for drift
				var missingFields []types.FieldType
				for name, field := range srcSchema.Fields {
					if _, exists := destSchema.Fields[name]; !exists {
						missingFields = append(missingFields, field)
					}
				}

				if len(missingFields) > 0 {
					log.Info().Str("resource", resName).Int("count", len(missingFields)).Msg("Detected schema drift, applying ALTERS")
					driftSchema := &types.Schema{
						ResourceName: resName,
						Fields:       make(map[string]types.FieldType),
					}
					for _, f := range missingFields {
						driftSchema.Fields[f.Name] = f
					}
					if err := dest.AlterResource(prepCtx, resName, driftSchema); err != nil {
						return fmt.Errorf("failed to apply schema drift changes for %s: %w", resName, err)
					}
				}
			} else {
				// Table does not exist, create it
				if err := dest.PrepareResource(prepCtx, resName, srcSchema); err != nil {
					return fmt.Errorf("failed to auto-create schema for %s: %w", resName, err)
				}
				log.Info().Str("resource", resName).Msg("Auto-created destination table")
			}
		} else {
			// Default behavior: validate the table already exists
			if err := dest.ValidateResource(prepCtx, resName, nil); err != nil {
				return fmt.Errorf("validating destination table %s: %w", resName, err)
			}
		}
		return nil
	}

	// FIX #8: When there are FK dependencies, schema prep MUST be sequential
	// (respecting topological order) so referenced tables are created before dependents.
	// When there are no dependencies, we can parallelize with a concurrency limit.
	if len(dependencies) > 0 {
		// Sequential schema prep respecting dependency ordering
		for _, resName := range migrationOrder {
			if err := prepareSchema(ctx, resName); err != nil {
				exitCode = 3
				return fmt.Errorf("pre-flight schema preparation failed: %w", err)
			}
		}
	} else {
		// FIX #14: Parallel with concurrency limit to avoid overwhelming the database
		g, prepCtx := errgroup.WithContext(ctx)
		concurrencyLimit := cfg.Workers
		if concurrencyLimit < minResourceConcurrency {
			concurrencyLimit = minResourceConcurrency
		}
		if concurrencyLimit > maxResourceConcurrency {
			concurrencyLimit = maxResourceConcurrency // Cap to prevent connection explosion
		}
		g.SetLimit(concurrencyLimit)

		for _, resName := range migrationOrder {
			resName := resName // closure capture
			g.Go(func() error {
				return prepareSchema(prepCtx, resName)
			})
		}

		if err := g.Wait(); err != nil {
			exitCode = 3
			return fmt.Errorf("pre-flight schema preparation failed: %w", err)
		}
	}

	// CONCURRENCY CONTROL: Global write semaphore prevents connection explosion (Issue #1)
	// Decoupled from cfg.Workers to allow higher pipeline throughput if DB allows.
	writeLimit := cfg.Workers * writePerWorkerFactor
	if writeLimit < minWriteLimit {
		writeLimit = minWriteLimit
	}

	// FIX #15: SQLite strictly requires serialized writes to avoid BUSY errors
	destScheme, _ := adapter.ParseScheme(cfg.DestDSN)
	if destScheme == "sqlite" {
		writeLimit = 1
	}

	writeSem := make(chan struct{}, writeLimit)
	
	transformer := pipeline.NewTransformer(cfg.Mappings, cfg.Workers)
	defer transformer.Stop()

	// ExecuteResource function to wrap pipeline logic (Now only streaming)
	executeResource := func(resourceName string) error {
		// Check if already completed
		// FIX(audit#1): read via stateStore snapshot — the raw map is mutated
		// concurrently by loader workers and cannot be read directly in parallel mode.
		if rs, ok := stateStore.SnapshotResource(resourceName); ok && rs.Status == types.StatusCompleted {
			log.Info().Str("resource", resourceName).Msg("Resource already completed, skipping")
			return nil
		}

		log.Info().Str("resource", resourceName).Msg("Starting resource migration")

		// RESUME LOGIC: Get last successful PK
		var lastPK interface{}
		if rs, ok := stateStore.SnapshotResource(resourceName); ok {
			lastPK = rs.LastPK
			if lastPK != nil {
				log.Info().Str("resource", resourceName).Interface("last_pk", lastPK).Msg("Resuming migration from checkpoint")
			}
		}

		// OPTIMIZATION: Buffer size scaled by workers to hide latency (Issue #8)
		fetchBuffer := cfg.Workers * fetchBufferPerWorker
		fetcher := pipeline.NewFetcher(src, cfg.BatchSize, fetchBuffer)
		
		// Use a cancellable context for this resource migration
		resCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		loader := pipeline.NewLoader(dest, dlqWriter, cfg.ErrorThreshold, cfg.Workers, writeSem)
		loader.SetStateStore(stateStore)

		dataChan := fetcher.Start(resCtx, resourceName, lastPK)
		transformChan := transformer.Start(resCtx, dataChan)
		errChan := loader.Start(resCtx, transformChan)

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
				case <-resCtx.Done():
					return
				}
			}
		}()

		var err error
		select {
		case err = <-errChan:
			if err != nil {
				cancel() // Immediately signal all components to stop on error
			}
		case <-ctx.Done():
			err = ctx.Err()
		}

		// AUDIT FIX #14: a closed batch channel means "no more batches", not
		// success. If the source producer failed mid-stream, fail this
		// resource instead of silently treating it as fully migrated.
		if err == nil {
			if ferr := fetcher.Err(); ferr != nil {
				err = fmt.Errorf("stream for %s ended early: %w", resourceName, ferr)
			}
		}

		close(done)

		// QUIESCE BEFORE FINAL STATE WRITE: errChan is closed by the loader's
		// closer goroutine only after ALL writer/fallback goroutines have
		// finished and the final in-memory checkpoint was applied. Draining it
		// guarantees the state flushed below includes every row committed up
		// to cancellation — otherwise a mid-batch cancel persists a stale
		// lastPK while newer rows are already in the destination, and resume
		// re-reads them into unique-constraint violations.
		for range errChan {
		}

		processed, failed := loader.GetStats()

		// Finalize state for this resource
		status := types.StatusCompleted
		if err != nil {
			status = types.StatusFailed
		}
		stateStore.UpdateResource(resourceName, func(rs *types.ResourceState) {
			rs.Status = status
			rs.RowsSynced += processed
		})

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
			return fmt.Errorf("executing resource %s: %w", resourceName, err)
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


// AUDIT FIX #32: real credential masking (was a no-op returning "[REDACTED]").
func maskDSN(raw string) string { return dsn.Mask(raw) }