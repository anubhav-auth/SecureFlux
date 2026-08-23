package types

import (
	"encoding/json"
	"fmt"
	"time"
)

// RecordMeta holds source-specific metadata for a record.
// Requirement: Phase 11 Deliverables [cite: 914]
type RecordMeta struct {
	SourceTimestamp time.Time         `json:"source_timestamp"`
	Version         int64             `json:"version"` // Optimistic locking version
	Partition       string            `json:"partition,omitempty"`
	Offset          int64             `json:"offset,omitempty"`
	Custom          map[string]string `json:"custom,omitempty"`
}

// SchemaHint provides optional type information for schemaless sources.
// Requirement: Phase 11 Deliverables [cite: 922]
type SchemaHint struct {
	Fields map[string]string `json:"fields"` // simplified FieldType for transport
}

// GenericRecord is the universal representation of a single data unit.
// Requirement: Phase 11 Deliverables [cite: 907]
type GenericRecord struct {
	ID       interface{}            `json:"id"`
	Resource string                 `json:"resource"`
	Data     map[string]interface{} `json:"data"`
	RawBytes []byte                 `json:"raw_bytes,omitempty"` // For BLOBs or raw JSON
	Metadata RecordMeta             `json:"metadata"`
	Schema   *SchemaHint            `json:"schema,omitempty"`
}

// MarshalJSON implements custom serialization for the record.
// Requirement: Phase 11 Deliverables [cite: 933]
func (r *GenericRecord) MarshalJSON() ([]byte, error) {
	// Standard JSON marshaling is usually sufficient for map[string]interface{},
	// but this hook allows us to handle special types (like time.Time or []byte)
	// if we switch to a more complex format later.
	type Alias GenericRecord
	return json.Marshal((*Alias)(r))
}

// UnmarshalJSON implements custom deserialization.
// Requirement: Phase 11 Deliverables [cite: 934]
func (r *GenericRecord) UnmarshalJSON(data []byte) error {
	type Alias GenericRecord
	aux := &Alias{}
	if err := json.Unmarshal(data, aux); err != nil {
		return fmt.Errorf("unmarshalling record JSON: %w", err)
	}
	*r = GenericRecord(*aux)
	return nil
}
