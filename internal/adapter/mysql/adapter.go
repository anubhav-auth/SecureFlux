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
		// AUDIT FIX #4: aligned with Capabilities() on destination.go — no
		// ON DUPLICATE KEY is implemented in WriteBatch, so claiming upsert
		// support here was a lie that depended on import order.
		SupportsUpsert:         false,
		SupportsSchemaCreation: true,
		SupportsIdempotent:     false,
	}

	adapter.RegisterSource("mysql", "MySQL", srcCaps, NewMySQLSourceFactory)
	adapter.RegisterDestination("mysql", "MySQL", destCaps, NewMySQLDestinationFactory)
}