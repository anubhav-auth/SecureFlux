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

// CompatibilityReport summarizes the handshake between source and destination.
type CompatibilityReport struct {
	Compatible        bool
	Warnings          []string
	Errors            []string
	SuggestedStrategy string
}

// CapabilityMatcher encapsulates logic for checking adapter compatibility.
type CapabilityMatcher struct{}

// MatchCapabilities analyzes source and destination capabilities to generate a report.
func (m *CapabilityMatcher) MatchCapabilities(src SourceCapabilities, dest DestinationCapabilities) CompatibilityReport {
	report := CompatibilityReport{
		Compatible: true,
		Warnings:   make([]string, 0),
		Errors:     make([]string, 0),
	}

	// 1. Dependency Strategy Suggestion
	if src.HasDependencies {
		report.SuggestedStrategy = "topological"
	} else {
		report.SuggestedStrategy = "alphabetical" // Default for NoSQL/Files
	}

	// 2. Schema Check
	if dest.RequiresSchema && !src.HasSchema && !dest.SupportsSchemaCreation {
		// Schema-less to Schema-full (e.g., MongoDB -> MySQL) requires explicit mapping or pre-created tables
		report.Warnings = append(report.Warnings, "Destination requires schema but source is schema-less. Ensure tables exist or mappings are exhaustive.")
	}

	// 3. Transaction Safety
	if !dest.SupportsTransactions {
		report.Warnings = append(report.Warnings, "Destination does not support transactions. Batch failures may result in partial data writes.")
	}

	return report
}

// RequiresDependencyResolution determines if complex sorting is needed.
func (m *CapabilityMatcher) RequiresDependencyResolution(src SourceCapabilities) bool {
	return src.HasDependencies
}

// SupportsTransactionalWrites checks if the destination can handle safe batch writes.
func (m *CapabilityMatcher) SupportsTransactionalWrites(dest DestinationCapabilities) bool {
	return dest.SupportsTransactions
}
