// internal/adapter/postgres/adapter.go
package postgres

import (
	"context"
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog/log"
)

func init() {
	log.Debug().Msg("Registering PostgreSQL adapters")
	
	srcCaps := adapter.SourceCapabilities{
		HasSchema: true, HasDependencies: true, SupportsCursors: true, 
		SupportsParallelRead: false, SupportsFilters: true, StreamsOrdered: true,
	}
	
	destCaps := adapter.DestinationCapabilities{
		RequiresSchema: true, SupportsTransactions: true, SupportsBulkInsert: true, 
		SupportsUpsert: true, SupportsSchemaCreation: false, SupportsIdempotent: true,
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