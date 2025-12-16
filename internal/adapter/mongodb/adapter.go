// internal/adapter/mongodb/adapter.go
package mongodb

import "github.com/anubhav-auth/synq/internal/adapter"

func init() {
	srcCaps := adapter.SourceCapabilities{
		HasSchema: false, HasDependencies: false, SupportsCursors: true,
	}
	destCaps := adapter.DestinationCapabilities{
		RequiresSchema: false, SupportsTransactions: false, SupportsBulkInsert: true, SupportsSchemaCreation: true,
	}

	adapter.RegisterSource("mongodb", "MongoDB", srcCaps, NewMongoDBSourceFactory)
	adapter.RegisterDestination("mongodb", "MongoDB", destCaps, NewMongoDBDestinationFactory)
}