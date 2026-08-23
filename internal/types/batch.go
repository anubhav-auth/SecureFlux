package types

// Row is the v1 representation (Keep for v1 compat).
type Row map[string]interface{}

// Batch is the v1 representation (Keep for v1 compat).
type Batch struct {
	TableName string
	Rows      []Row
	Error     error
}

// RecordError captures failures specific to a single record within a batch.
type RecordError struct {
	ID    string
	Error error
}

// SourceMetadata captures batch-level metadata from the source adapter.
type SourceMetadata struct {
	CursorPosition string
	BatchID        string
}

// GenericBatch is the v2 universal batch container.
// Requirement: Phase 11 Deliverables [cite: 924]
type GenericBatch struct {
	BatchID    string
	Resource   string
	Records    []GenericRecord
	SourceMeta SourceMetadata
	Errors     []RecordError
}

