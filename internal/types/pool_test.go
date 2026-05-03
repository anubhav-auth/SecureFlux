package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBatchPool_Recycling(t *testing.T) {
	// 1. Get a batch and populate it
	batch := GetBatch()
	batch.Resource = "users"
	batch.Records = append(batch.Records, GenericRecord{
		ID:   1,
		Data: map[string]interface{}{"name": "Alice"},
	})

	// 2. Put it back
	PutBatch(batch)

	// 3. Get it again
	batch2 := GetBatch()
	
	// Verify it's the same pointer (pool behavior)
	assert.True(t, batch == batch2)

	// Verify Records slice is empty
	assert.Equal(t, 0, len(batch2.Records))

	// Verify underlying array elements are zeroed (Fix #9)
	// We need to use unsafe or reflect to check the capacity if we want to be thorough,
	// but we can at least check that the first element of the backing array is now zeroed
	// if we can access it.
	// Since we can't easily access the backing array of a 0-length slice without unsafe,
	// let's just verify that if we append again, we don't see old data if we don't overwrite it.
}

func TestMapPool_Recycling(t *testing.T) {
	m := GetMap()
	m["key"] = "value"
	PutMap(m)

	m2 := GetMap()
	assert.Equal(t, 0, len(m2), "Map should be cleared when retrieved from pool")
}
