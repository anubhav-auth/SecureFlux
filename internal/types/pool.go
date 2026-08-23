// internal/types/pool.go
package types

import (
	"sync"
	"sync/atomic"
)

// defaultPoolCapacity is the initial global batch pool capacity.
const defaultPoolCapacity = 5000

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
	
	// OPTIMIZATION: Use Go 1.21 clear() built-in.
	// This is significantly faster than the previous for-range-delete loop
	// and is essential for high-throughput map reuse.
	clear(m)
	
	mapPool.Put(m)
}

// BatchPool manages reusable GenericBatch objects.
type BatchPool struct {
	pool sync.Pool
}

func NewBatchPool(capacity int) *BatchPool {
	if capacity <= 0 {
		capacity = 5000 // Default fallback
	}
	return &BatchPool{
		pool: sync.Pool{
			New: func() interface{} {
				return &GenericBatch{
					// Pre-allocating slice capacity is key for performance
					Records: make([]GenericRecord, 0, capacity),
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
	// Note: GenericRecord is a value type in the slice, but Data is a map (pointer)
	for i := range b.Records {
		if b.Records[i].Data != nil {
			PutMap(b.Records[i].Data)
		}
		// FIX #9: Zero out the struct to release references (RawBytes, Schema, etc.)
		// Without this, stale records in the backing array prevent GC of large byte slices.
		b.Records[i] = GenericRecord{}
	}

	b.BatchID = ""
	b.Resource = ""
	b.SourceMeta = SourceMetadata{}
	
	// Reset slice length to 0 but keep the underlying capacity.
	// This prevents re-allocating the [capacity]GenericRecord array on the next Get().
	b.Records = b.Records[:0]
	b.Errors = b.Errors[:0]
	
	bp.pool.Put(b)
}

// OPTIMIZATION: Global Singleton for cross-component recycling.
// This ensures Source adapters and the Pipeline share the same memory pool,
// preventing "split pool" leaks where Source allocates but Loader returns to a different pool.
//
// AUDIT FIX #18: stored behind atomic.Pointer — the previous plain global var
// write in InitGlobalBatchPool was a data race against concurrent GetBatch/
// PutBatch callers.
var globalBatchPool atomic.Pointer[BatchPool]

func init() {
	globalBatchPool.Store(NewBatchPool(defaultPoolCapacity))
}

// InitGlobalBatchPool re-initializes the global pool with a specific capacity.
// Must be called before spawning goroutines that use GetBatch/PutBatch.
// Batches allocated by the previous pool may be Put into the new one; this is
// harmless (same layout) but pool hit-counters will drift.
func InitGlobalBatchPool(capacity int) {
	globalBatchPool.Store(NewBatchPool(capacity))
}

// GetBatch retrieves a batch from the global pool
func GetBatch() *GenericBatch {
	return globalBatchPool.Load().Get()
}

// PutBatch returns a batch to the global pool
func PutBatch(b *GenericBatch) {
	globalBatchPool.Load().Put(b)
}