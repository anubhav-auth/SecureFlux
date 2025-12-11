package types

import (
	"sync"
)

type Row map[string]interface{}

type Batch struct {
	TableName string
	Rows      []Row
	Error     error 
}

// GenericBatch is a placeholder for the v2 universal batch structure.
// Detailed implementation will be added in Phase 11.
type GenericBatch struct {
	ID string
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
	b.TableName = ""
	b.Rows = b.Rows[:0]
	bp.pool.Put(b)
}