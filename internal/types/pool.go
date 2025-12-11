package types

import "sync"

// BatchPool manages reusable GenericBatch objects.
// Requirement: Phase 11 Deliverables 
type BatchPool struct {
	pool sync.Pool
}

func NewBatchPool() *BatchPool {
	return &BatchPool{
		pool: sync.Pool{
			New: func() interface{} {
				// Pre-allocate slice capacity to reduce re-allocations
				return &GenericBatch{
					Records: make([]GenericRecord, 0, 5000),
				}
			},
		},
	}
}

func (bp *BatchPool) Get() *GenericBatch {
	return bp.pool.Get().(*GenericBatch)
}

func (bp *BatchPool) Put(b *GenericBatch) {
	// Clear data to prevent leaks before returning to pool
	b.BatchID = ""
	b.Resource = ""
	b.SourceMeta = SourceMetadata{}
	
	// Clear records but keep capacity
	// Note: We should ideally loop and clear maps inside records if we want 
	// total memory release, but clearing the slice length is often sufficient 
	// for batch processing where old maps will be GC'd.
	b.Records = b.Records[:0]
	b.Errors = b.Errors[:0]
	
	bp.pool.Put(b)
}

// RecordPool manages reusable GenericRecord objects (optional optimization).
// Requirement: Phase 11 Deliverables [cite: 931]
type RecordPool struct {
	pool sync.Pool
}

func NewRecordPool() *RecordPool {
	return &RecordPool{
		pool: sync.Pool{
			New: func() interface{} {
				return &GenericRecord{
					Data: make(map[string]interface{}),
				}
			},
		},
	}
}

func (rp *RecordPool) Get() *GenericRecord {
	return rp.pool.Get().(*GenericRecord)
}

func (rp *RecordPool) Put(r *GenericRecord) {
	r.ID = ""
	r.Resource = ""
	r.RawBytes = nil
	// Clear map
	for k := range r.Data {
		delete(r.Data, k)
	}
	rp.pool.Put(r)
}