package adapter

// AdapterConfig holds configuration for initializing an adapter.
type AdapterConfig struct {
	DSN     string            // Connection string
	Options map[string]string // Adapter-specific options (e.g., "batch_size", "read_preference")
}

// WriteResult captures the outcome of a batch write operation.
type WriteResult struct {
	RowsWritten int64
	RowsFailed  int64
	Errors      []error // Specific errors encountered during the batch
}