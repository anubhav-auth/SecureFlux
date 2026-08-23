package postgres

import (
	"context"

	"github.com/anubhav-auth/synq/internal/adapter"
)

func init() {
	srcCaps := adapter.SourceCapabilities{
		HasSchema:            true,
		HasDependencies:      true,
		SupportsCursors:      true,
		// AUDIT FIX #4: single source of truth. The pool-backed source
		// supports parallel reads (source.go postgresCaps); the old inline
		// false here contradicted it depending on import order.
		SupportsParallelRead: true,
		SupportsFilters:      true,
		StreamsOrdered:       true,
	}

	destCaps := adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsUpsert:         true,
		SupportsSchemaCreation: true,
		SupportsIdempotent:     true,
	}

	adapter.RegisterSource("postgres", "PostgreSQL", srcCaps, func(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
		src := NewPostgresSource()
		if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
			src.allowInsecure = true
		}
		return src, src.Connect(context.Background(), cfg)
	})

	adapter.RegisterDestination("postgres", "PostgreSQL", destCaps, NewPostgresDestinationFactory)
}