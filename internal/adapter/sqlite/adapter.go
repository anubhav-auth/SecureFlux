package sqlite

import "github.com/anubhav-auth/synq/internal/adapter"

// init registers the SQLite adapters with the global registry.
func init() {
	adapter.RegisterSource("sqlite", "SQLite", NewSQLiteSourceFactory)
	adapter.RegisterDestination("sqlite", "SQLite", NewSQLiteDestinationFactory)
}