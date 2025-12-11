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

// Clone creates a deep copy of the GenericBatch.
// Requirement: Phase 11 Deliverables [cite: 935]
func (b *GenericBatch) Clone() GenericBatch {
	newBatch := GenericBatch{
		BatchID:    b.BatchID,
		Resource:   b.Resource,
		SourceMeta: b.SourceMeta, // Value copy is fine
		Records:    make([]GenericRecord, len(b.Records)),
		Errors:     make([]RecordError, len(b.Errors)),
	}

	// Deep copy records
	for i, r := range b.Records {
		newRec := r // Shallow copy struct fields
		// Deep copy the Data map
		if r.Data != nil {
			newRec.Data = make(map[string]interface{}, len(r.Data))
			for k, v := range r.Data {
				newRec.Data[k] = v
			}
		}
		// Deep copy RawBytes
		if r.RawBytes != nil {
			newRec.RawBytes = make([]byte, len(r.RawBytes))
			copy(newRec.RawBytes, r.RawBytes)
		}
		newBatch.Records[i] = newRec
	}

	copy(newBatch.Errors, b.Errors)
	return newBatch
}