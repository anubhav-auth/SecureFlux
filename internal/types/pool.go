package types

import (
	"sync"
)

// MapPool reduces GC pressure by recycling map[string]interface{}
var mapPool = sync.Pool{
	New: func() interface{} {
		// Pre-allocate decent size to avoid growth resizing
		return make(map[string]interface{}, 32)
	},
}

// GetMap retrieves a map from the pool
func GetMap() map[string]interface{} {
	return mapPool.Get().(map[string]interface{})
}

// PutMap clears and returns a map to the pool
func PutMap(m map[string]interface{}) {
	if m == nil {
		return
	}
	// Clear the map for reuse
	for k := range m {
		delete(m, k)
	}
	mapPool.Put(m)
}

// BatchPool manages reusable GenericBatch objects.
type BatchPool struct {
	pool sync.Pool
}

func NewBatchPool() *BatchPool {
	return &BatchPool{
		pool: sync.Pool{
			New: func() interface{} {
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
	// Recycle maps inside records
	for _, r := range b.Records {
		if r.Data != nil {
			PutMap(r.Data)
		}
	}

	b.BatchID = ""
	b.Resource = ""
	b.SourceMeta = SourceMetadata{}
	b.Records = b.Records[:0]
	b.Errors = b.Errors[:0]
	
	bp.pool.Put(b)
}