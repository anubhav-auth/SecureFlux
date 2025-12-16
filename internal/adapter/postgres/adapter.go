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
		SupportsParallelRead: false,
		SupportsFilters:      true,
		StreamsOrdered:       true,
	}

	destCaps := adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsUpsert:         true,
		SupportsSchemaCreation: false,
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