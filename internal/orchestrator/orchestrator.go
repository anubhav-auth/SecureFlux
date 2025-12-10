package orchestrator

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/pipeline"
	"github.com/anubhav-auth/synq/internal/resolver"
	"github.com/anubhav-auth/synq/internal/types"
)

// Run executes the full migration workflow based on the provided config.
func Run(ctx context.Context, cfg *config.Config) error {
	log.Printf("Starting Synq Migration...")
	log.Printf("Source: %s", maskDSN(cfg.SourceDSN))
	log.Printf("Destination: %s", maskDSN(cfg.DestDSN))

	// 1. Initialize Adapters
	src := adapter.NewPostgresAdapter()
	if err := src.Open(ctx, cfg.SourceDSN); err != nil {
		return fmt.Errorf("failed to open source: %w", err)
	}
	defer src.Close(ctx)

	dest := adapter.NewMySQLAdapter()
	if err := dest.Open(ctx, cfg.DestDSN); err != nil {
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
	log.Println("Introspecting schema...")
	tables, err := src.GetTables(ctx)
	if err != nil {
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
		return fmt.Errorf("dependency resolution failed: %w", err)
	}
	log.Printf("Resolved migration order: %v", migrationOrder)

	// 5. Execute Pipeline
	batchPool := types.NewBatchPool()
	startTime := time.Now()

	[cite_start]// Initialize Transformer with configuration mappings [cite: 588]
	transformer := pipeline.NewTransformer(cfg.Mappings)

	for _, table := range migrationOrder {
		log.Printf("Migrating table: %s...", table)

		fetcher := pipeline.NewFetcher(src, batchPool, cfg.BatchSize)
		// Pass error threshold from config
		loader := pipeline.NewLoader(dest, batchPool, dlqWriter, cfg.ErrorThreshold)

		[cite_start]// Pipeline Wiring: Fetcher -> Transformer -> Loader [cite: 140, 151]
		dataChan := fetcher.Start(ctx, table)
		transformChan := transformer.Start(ctx, dataChan)
		errChan := loader.Start(ctx, transformChan)

		if err := <-errChan; err != nil {
			return fmt.Errorf("migration failed for table %s: %w", table, err)
		}
	}

	log.Printf("Full migration successful! Time elapsed: %v", time.Since(startTime))
	return nil
}

// Helper to hide passwords in logs (Security Requirement TR-22)
func maskDSN(dsn string) string {
	// Simple heuristic: if it looks like a standard DSN, mask it.
	// In production, use a regex or parsed URL.
	return "[REDACTED]"
}