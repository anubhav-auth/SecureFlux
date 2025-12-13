// internal/adapter/mysql/adapter.go
package mysql

import (
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog/log"
)

func init() {
	log.Debug().Msg("Registering MySQL adapters")

	srcCaps := adapter.SourceCapabilities{
		HasSchema: true, HasDependencies: true, SupportsCursors: false, 
		SupportsParallelRead: false, SupportsFilters: true, StreamsOrdered: true,
	}

	destCaps := adapter.DestinationCapabilities{
		RequiresSchema: true, SupportsTransactions: true, SupportsBulkInsert: true, 
		SupportsUpsert: true, SupportsSchemaCreation: false, SupportsIdempotent: false,
	}

	adapter.RegisterSource("mysql", "MySQL", srcCaps, NewMySQLSourceFactory)
	adapter.RegisterDestination("mysql", "MySQL", destCaps, NewMySQLDestinationFactory)
}