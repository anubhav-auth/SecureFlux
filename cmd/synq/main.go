package main

import (
	"context"
	"log"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/dlq"
	"github.com/anubhav-auth/synq/internal/pipeline"
	"github.com/anubhav-auth/synq/internal/resolver"
	"github.com/anubhav-auth/synq/internal/types"
)

func main() {
	log.Println("Starting Synq Phase 4: Failure Isolation...")

	// 1. Configuration (Hardcoded for MVP)
	srcDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	destDSN := "user:password@tcp(localhost:3306)/dest_db"
	dlqPath := "failures.jsonl"
	errorThreshold := 0.05 // 5% failure rate

	ctx := context.Background()

	// 2. Initialize Adapters
	src := adapter.NewPostgresAdapter()
	if err := src.Open(ctx, srcDSN); err != nil {
		log.Fatalf("Failed to open source: %v", err)
	}
	defer src.Close(ctx)

	dest := adapter.NewMySQLAdapter()
	if err := dest.Open(ctx, destDSN); err != nil {
		log.Fatalf("Failed to open destination: %v", err)
	}
	defer dest.Close(ctx)

	// 3. Initialize Dead Letter Queue (DLQ)
	dlqWriter, err := dlq.NewDLQWriter(dlqPath)
	if err != nil {
		log.Fatalf("Failed to initialize DLQ: %v", err)
	}
	defer dlqWriter.Close()

	// 4. Introspection & Dependency Building
	log.Println("Introspecting schema...")
	tables, err := src.GetTables(ctx)
	if err != nil {
		log.Fatalf("Failed to get tables: %v", err)
	}

	// Map: TableName -> List of tables it depends on
	dependencies := make(map[string][]string)

	for _, table := range tables {
		fks, err := src.GetForeignKeys(ctx, table)
		if err != nil {
			log.Fatalf("Failed to get FKs for table %s: %v", table, err)
		}

		var deps []string
		for _, fk := range fks {
			deps = append(deps, fk.RefTableName)
		}
		dependencies[table] = deps
	}

	// 5. Resolve Order
	migrationOrder, err := resolver.ResolveOrder(dependencies)
	if err != nil {
		log.Fatalf("Dependency resolution failed: %v", err)
	}
	log.Printf("Resolved migration order: %v", migrationOrder)

	// 6. Execute Migration Pipeline
	batchPool := types.NewBatchPool()
	startTime := time.Now()

	for _, table := range migrationOrder {
		log.Printf("Migrating table: %s...", table)

		// Pipeline Components
		// Fetcher: Reads from Source
		fetcher := pipeline.NewFetcher(src, batchPool, 5000)

		// Loader: Writes to Dest, handles failures via DLQ
		// We create a new Loader per table to track stats (total/failed) for that table
		loader := pipeline.NewLoader(dest, batchPool, dlqWriter, errorThreshold)

		// Pipeline Connection: Fetcher -> Loader
		dataChan := fetcher.Start(ctx, table)
		errChan := loader.Start(ctx, dataChan)

		// Wait for completion
		if err := <-errChan; err != nil {
			log.Fatalf("Migration failed for table %s: %v", table, err)
		}
	}

	log.Printf("Full migration successful! Time elapsed: %v", time.Since(startTime))
}