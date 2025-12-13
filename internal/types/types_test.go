package types

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestGenericRecord_Serialization(t *testing.T) {
	// Requirement: Phase 11 Deliverables [cite: 937]
	ts := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	
	rec := GenericRecord{
		ID:       "rec_123",
		Resource: "users",
		Data: map[string]interface{}{
			"email": "test@example.com",
			"age":   30.0, // JSON numbers are floats
			"active": true,
		},
		Metadata: RecordMeta{
			SourceTimestamp: ts,
			Version:         1,
		},
	}

	// 1. Marshal
	bytes, err := rec.MarshalJSON()
	assert.NoError(t, err)
	assert.Contains(t, string(bytes), "test@example.com")
	assert.Contains(t, string(bytes), "rec_123")

	// 2. Unmarshal
	var rec2 GenericRecord
	err = rec2.UnmarshalJSON(bytes)
	assert.NoError(t, err)

	assert.Equal(t, rec.ID, rec2.ID)
	assert.Equal(t, rec.Data["email"], rec2.Data["email"])
	
	// Verify Time handling (round-trip usually parses back as string or requires standardizing)
	// In standard Go JSON, time structs round trip correctly.
	assert.Equal(t, rec.Metadata.SourceTimestamp, rec2.Metadata.SourceTimestamp)
}

func TestGenericBatch_Clone(t *testing.T) {
	// Requirement: Phase 11 Deliverables [cite: 935]
	original := GenericBatch{
		BatchID:  "batch_1",
		Resource: "users",
		Records: []GenericRecord{
			{
				ID: "1",
				Data: map[string]interface{}{"key": "value"},
			},
		},
	}

	clone := original.Clone()

	// Verify deep copy
	assert.Equal(t, original.BatchID, clone.BatchID)
	assert.Equal(t, original.Records[0].Data["key"], clone.Records[0].Data["key"])

	// Modify clone, original should stay same
	clone.Records[0].Data["key"] = "modified"
	assert.Equal(t, "value", original.Records[0].Data["key"])
	assert.Equal(t, "modified", clone.Records[0].Data["key"])
}

func TestBatchPool_Lifecycle(t *testing.T) {
	// Requirement: Phase 11 Deliverables [cite: 938]
	pool := NewBatchPool()

	// 1. Get
	b := pool.Get()
	assert.NotNil(t, b)
	assert.Equal(t, 0, len(b.Records))

	// 2. Use
	b.Resource = "users"
	b.Records = append(b.Records, GenericRecord{ID: "1"})

	// 3. Put
	pool.Put(b)

	// 4. Get Again (Should be clean)
	b2 := pool.Get()
	assert.Equal(t, "", b2.Resource)
	assert.Equal(t, 0, len(b2.Records))
	// Capacity should be preserved (though implementation detail)
	assert.True(t, cap(b2.Records) > 0)
}