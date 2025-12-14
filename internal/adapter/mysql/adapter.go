package mysql

import (
	"github.com/anubhav-auth/synq/internal/adapter"
)

func init() {
	srcCaps := adapter.SourceCapabilities{
		HasSchema:            true,
		HasDependencies:      true,
		SupportsCursors:      false,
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
		SupportsIdempotent:     false,
	}

	adapter.RegisterSource("mysql", "MySQL", srcCaps, NewMySQLSourceFactory)
	adapter.RegisterDestination("mysql", "MySQL", destCaps, NewMySQLDestinationFactory)
}