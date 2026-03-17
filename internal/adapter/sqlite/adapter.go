// internal/adapter/sqlite/adapter.go
package sqlite

import "github.com/anubhav-auth/synq/internal/adapter"

// init registers the SQLite adapters with the global registry.
func init() {
	srcCaps := adapter.SourceCapabilities{
		HasSchema: true, HasDependencies: true, SupportsCursors: false,
	}
	destCaps := adapter.DestinationCapabilities{
		RequiresSchema: true, SupportsTransactions: true, SupportsBulkInsert: true, SupportsSchemaCreation: true,
	}

	adapter.RegisterSource("sqlite", "SQLite", srcCaps, NewSQLiteSourceFactory)
	adapter.RegisterDestination("sqlite", "SQLite", destCaps, NewSQLiteDestinationFactory)
}