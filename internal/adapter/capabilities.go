package adapter

// SourceCapabilities describes what a source adapter can do.
type SourceCapabilities struct {
	HasSchema            bool // True if source enforces schema (SQL); False for NoSQL/Files
	HasDependencies      bool // True if source has FKs or explicit relationships
	SupportsCursors      bool // True if adapter supports server-side cursors
	SupportsParallelRead bool // True if resource can be read in parallel (sharding/partitioning)
	SupportsFilters      bool // True if adapter supports server-side filtering
	StreamsOrdered       bool // True if data is returned in a deterministic order
}

// DestinationCapabilities describes what a destination adapter can do.
type DestinationCapabilities struct {
	RequiresSchema         bool // True if destination requires table/collection existence before write
	SupportsTransactions   bool // True if writes can be wrapped in transactions
	SupportsBulkInsert     bool // True if adapter supports multi-row inserts
	SupportsUpsert         bool // True if adapter handles "INSERT ... ON CONFLICT"
	SupportsSchemaCreation bool // True if adapter can create tables/collections
	SupportsIdempotent     bool // True if re-running a batch is safe without cleanup
}