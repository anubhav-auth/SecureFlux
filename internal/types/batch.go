package types

import (
	"sync"
)

// Row represents a single database row as a map of column names to values.
type Row map[string]interface{}

// Batch represents a chunk of rows for a specific table.
type Batch struct {
	TableName string
	Rows      []Row
}

// BatchPool manages reusable Batch objects to reduce GC pressure.
// Requirement: TR-13
type BatchPool struct {
	pool sync.Pool
}

// NewBatchPool initializes a pool for Batches.
func NewBatchPool() *BatchPool {
	return &BatchPool{
		pool: sync.Pool{
			New: func() interface{} {
				// Pre-allocate a slice with capacity to avoid resizing in common cases.
				// We'll assume a default batch size of 5000 (from config defaults),
				// but this can grow dynamically if needed.
				return &Batch{
					Rows: make([]Row, 0, 5000),
				}
			},
		},
	}
}

// Get retrieves a Batch from the pool.
func (bp *BatchPool) Get() *Batch {
	return bp.pool.Get().(*Batch)
}

// Put resets the Batch and returns it to the pool.
func (bp *BatchPool) Put(b *Batch) {
	// Clear the slice but keep the capacity
	// This is critical for memory reuse.
	// Note: We need to nil out pointers in the map to prevent memory leaks if we were reusing maps,
	// but since we are clearing the slice of Rows, the Row maps themselves will be GC'd 
	// unless we also pool the Row maps. For MVP, pooling the Batch slice is the priority.
	
	b.TableName = ""
	b.Rows = b.Rows[:0]
	bp.pool.Put(b)
}