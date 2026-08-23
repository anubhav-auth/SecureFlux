// internal/pipeline/state_store.go
package pipeline

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
)

type StateStore interface {
	Load() (*types.MigrationState, error)
	Save(state *types.MigrationState) error
	UpdateResource(resource string, update func(*types.ResourceState)) error
	SnapshotResource(resource string) (types.ResourceState, bool)
}

// FlushableStateStore extends StateStore with lifecycle methods for debounced flushing.
type FlushableStateStore interface {
	StateStore
	// StartFlusher begins the background disk flush goroutine.
	StartFlusher()
	// StopFlusher stops the background flusher and performs a final synchronous flush.
	StopFlusher()
}

type FileStateStore struct {
	path  string
	mu    sync.RWMutex
	state *types.MigrationState
	dirty bool          // FIX #1: track if in-memory state has unflushed changes
	done  chan struct{} // signals the flusher goroutine to stop
	once  sync.Once     // ensures StopFlusher is idempotent
}

func NewFileStateStore(path string) *FileStateStore {
	return &FileStateStore{
		path: path,
		done: make(chan struct{}),
	}
}

// StartFlusher begins a background goroutine that flushes dirty state to disk
// every 5 seconds, preventing the per-checkpoint disk I/O bottleneck.
func (f *FileStateStore) StartFlusher() {
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := f.flushIfDirty(); err != nil {
					log.Warn().Err(err).Msg("Background state flush failed")
				}
			case <-f.done:
				return
			}
		}
	}()
}

// StopFlusher stops the background flusher and performs one final synchronous flush.
func (f *FileStateStore) StopFlusher() {
	f.once.Do(func() {
		close(f.done)
		if err := f.flushIfDirty(); err != nil {
			log.Error().Err(err).Msg("Final state flush failed")
		}
	})
}

// flushIfDirty writes the state to disk only if it has been modified since the last flush.
func (f *FileStateStore) flushIfDirty() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.dirty || f.state == nil {
		return nil
	}

	if err := f.writeToDiskLocked(); err != nil {
		return fmt.Errorf("flushing state to %s: %w", f.path, err)
	}
	f.dirty = false
	return nil
}

// writeToDiskLocked serializes and writes the state to disk.
// Caller MUST hold f.mu.
func (f *FileStateStore) writeToDiskLocked() error {
	if f.path == "" {
		return nil // No-op if no path provided
	}

	data, err := json.MarshalIndent(f.state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling state: %w", err)
	}
	// Atomic write: write to temp file then rename to prevent corruption on crash
	tmpPath := f.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("marshalling state: %w", err)
	}
	return os.Rename(tmpPath, f.path)
}

func (f *FileStateStore) Load() (*types.MigrationState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.state != nil {
		return f.state, nil
	}

	if f.path == "" {
		f.state = &types.MigrationState{
			Resources: make(map[string]types.ResourceState),
			UpdatedAt: time.Now(),
		}
		return f.state, nil
	}

	data, err := os.ReadFile(f.path)
	if err != nil {
		if os.IsNotExist(err) {
			f.state = &types.MigrationState{
				Resources: make(map[string]types.ResourceState),
				UpdatedAt: time.Now(),
			}
			return f.state, nil
		}
		return nil, err
	}

	var state types.MigrationState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	if state.Resources == nil {
		state.Resources = make(map[string]types.ResourceState)
	}
	f.state = &state
	return f.state, nil
}

func (f *FileStateStore) Save(state *types.MigrationState) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	state.UpdatedAt = time.Now()
	f.state = state
	f.dirty = true

	// Save is an explicit call, so also flush to disk immediately
	return f.writeToDiskLocked()
}

// FIX #1: UpdateResource no longer writes to disk on every call.
// It updates state in-memory (fast, lock-protected) and marks dirty.
// The background flusher handles disk persistence.
//
// Also fixes the DEADLOCK: the old code called f.Load() while holding f.mu,
// and f.Load() also tries to acquire f.mu → deadlock.
// Now we use loadLocked() which doesn't re-acquire the mutex.
func (f *FileStateStore) UpdateResource(resource string, update func(*types.ResourceState)) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.state == nil {
		// FIX: Use inline loading instead of calling f.Load() which would deadlock
		if err := f.loadLocked(); err != nil {
			return fmt.Errorf("loading checkpoint state: %w", err)
		}
	}

	rs := f.state.Resources[resource]
	rs.ResourceName = resource
	update(&rs)
	rs.UpdatedAt = time.Now()
	f.state.Resources[resource] = rs
	f.state.UpdatedAt = time.Now()

	// Mark dirty for background flush instead of writing to disk immediately
	f.dirty = true
	return nil
}

// SnapshotResource returns a copy of the resource's state, safe for
// concurrent use with UpdateResource. Unlike Load(), which returns the same
// map pointer the store mutates, this reads under the store's lock.
func (f *FileStateStore) SnapshotResource(resource string) (types.ResourceState, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.state == nil {
		return types.ResourceState{}, false
	}
	rs, ok := f.state.Resources[resource]
	return rs, ok // value copy; deep-copy here if ResourceState gains reference fields
}

// loadLocked initializes f.state from disk. Caller MUST hold f.mu.
func (f *FileStateStore) loadLocked() error {
	if f.path == "" {
		f.state = &types.MigrationState{
			Resources: make(map[string]types.ResourceState),
			UpdatedAt: time.Now(),
		}
		return nil
	}

	data, err := os.ReadFile(f.path)
	if err != nil {
		if os.IsNotExist(err) {
			f.state = &types.MigrationState{
				Resources: make(map[string]types.ResourceState),
				UpdatedAt: time.Now(),
			}
			return nil
		}
		return fmt.Errorf("flushing state to %s: %w", f.path, err)
	}

	var state types.MigrationState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("flushing state to %s: %w", f.path, err)
	}
	if state.Resources == nil {
		state.Resources = make(map[string]types.ResourceState)
	}
	f.state = &state
	return nil
}
