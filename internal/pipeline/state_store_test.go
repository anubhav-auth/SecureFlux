package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileStateStore_LoadCreatesNewState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	state, err := store.Load()

	require.NoError(t, err)
	assert.NotNil(t, state)
	assert.NotNil(t, state.Resources)
	assert.Empty(t, state.Resources)
}

func TestFileStateStore_LoadExistingState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	// Write a state file manually
	existing := &types.MigrationState{
		Resources: map[string]types.ResourceState{
			"users": {
				ResourceName: "users",
				RowsSynced:   500,
				Status:       types.StatusInProgress,
			},
		},
		UpdatedAt: time.Now(),
	}
	data, _ := json.MarshalIndent(existing, "", "  ")
	os.WriteFile(path, data, 0644)

	store := NewFileStateStore(path)
	state, err := store.Load()

	require.NoError(t, err)
	assert.Equal(t, int64(500), state.Resources["users"].RowsSynced)
	assert.Equal(t, types.StatusInProgress, state.Resources["users"].Status)
}

func TestFileStateStore_LoadCachesState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	state1, _ := store.Load()
	state2, _ := store.Load()

	assert.Same(t, state1, state2, "Load should return cached state on second call")
}

func TestFileStateStore_UpdateResourceNoDiskWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load() // Initialize state

	// UpdateResource should NOT write to disk immediately (Fix #1)
	err := store.UpdateResource("users", func(rs *types.ResourceState) {
		rs.RowsSynced = 1000
		rs.Status = types.StatusInProgress
	})
	require.NoError(t, err)

	// Verify in-memory state is updated
	store.mu.Lock()
	assert.Equal(t, int64(1000), store.state.Resources["users"].RowsSynced)
	assert.True(t, store.dirty, "State should be marked dirty after UpdateResource")
	store.mu.Unlock()

	// Verify file does NOT exist yet (no disk write on UpdateResource)
	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err), "State file should not exist before flush")
}

func TestFileStateStore_UpdateResourceNoDeadlock(t *testing.T) {
	// This test verifies Fix #1: UpdateResource no longer deadlocks
	// when f.state is nil (the old code called f.Load() while holding f.mu)
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	// Do NOT call Load() first — state is nil, triggering the fallback path

	done := make(chan struct{})
	go func() {
		defer close(done)
		err := store.UpdateResource("orders", func(rs *types.ResourceState) {
			rs.RowsSynced = 42
		})
		assert.NoError(t, err)
	}()

	select {
	case <-done:
		// Success — did not deadlock
	case <-time.After(2 * time.Second):
		t.Fatal("UpdateResource deadlocked (Fix #1 regression)")
	}

	// Verify the update actually worked
	store.mu.Lock()
	assert.Equal(t, int64(42), store.state.Resources["orders"].RowsSynced)
	store.mu.Unlock()
}

func TestFileStateStore_FlushIfDirtyWritesToDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load()

	store.UpdateResource("products", func(rs *types.ResourceState) {
		rs.RowsSynced = 999
		rs.Status = types.StatusCompleted
	})

	// Manually trigger flush
	err := store.flushIfDirty()
	require.NoError(t, err)

	// Verify the file was written
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var loaded types.MigrationState
	err = json.Unmarshal(data, &loaded)
	require.NoError(t, err)
	assert.Equal(t, int64(999), loaded.Resources["products"].RowsSynced)
}

func TestFileStateStore_FlushIfDirtySkipsWhenClean(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load()

	// Don't modify anything — dirty should be false
	err := store.flushIfDirty()
	require.NoError(t, err)

	// No file should have been created
	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err))
}

func TestFileStateStore_AtomicWriteViaTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load()

	store.UpdateResource("test", func(rs *types.ResourceState) {
		rs.RowsSynced = 100
	})

	err := store.flushIfDirty()
	require.NoError(t, err)

	// Verify the .tmp file is cleaned up (rename should have removed it)
	tmpPath := path + ".tmp"
	_, err = os.Stat(tmpPath)
	assert.True(t, os.IsNotExist(err), "Temp file should not linger after atomic write")
}

func TestFileStateStore_ConcurrentUpdates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load()

	var wg sync.WaitGroup
	numGoroutines := 50
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			err := store.UpdateResource("concurrent_table", func(rs *types.ResourceState) {
				rs.RowsSynced += 1
			})
			assert.NoError(t, err)
		}(i)
	}

	wg.Wait()

	store.mu.Lock()
	assert.Equal(t, int64(numGoroutines), store.state.Resources["concurrent_table"].RowsSynced)
	store.mu.Unlock()
}

func TestFileStateStore_StartStopFlusher(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load()

	store.StartFlusher()

	// Make updates
	store.UpdateResource("flusher_test", func(rs *types.ResourceState) {
		rs.RowsSynced = 777
	})

	// Stop flusher — should trigger a final sync flush
	store.StopFlusher()

	// Verify the data was persisted
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var loaded types.MigrationState
	err = json.Unmarshal(data, &loaded)
	require.NoError(t, err)
	assert.Equal(t, int64(777), loaded.Resources["flusher_test"].RowsSynced)
}

func TestFileStateStore_StopFlusherIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)
	store.Load()
	store.StartFlusher()

	// Should not panic on multiple calls
	store.StopFlusher()
	store.StopFlusher()
	store.StopFlusher()
}

func TestFileStateStore_SaveWritesImmediately(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := NewFileStateStore(path)

	state := &types.MigrationState{
		Resources: map[string]types.ResourceState{
			"immediate": {
				ResourceName: "immediate",
				RowsSynced:   42,
			},
		},
	}

	err := store.Save(state)
	require.NoError(t, err)

	// Should be on disk immediately
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var loaded types.MigrationState
	json.Unmarshal(data, &loaded)
	assert.Equal(t, int64(42), loaded.Resources["immediate"].RowsSynced)
}
