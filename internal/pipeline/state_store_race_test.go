package pipeline

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/anubhav-auth/synq/internal/types"
)

// Regression test for AUDIT.md issue #1: SnapshotResource must be safe to
// call concurrently with UpdateResource (concurrent map read/write panic).
func TestSnapshotResourceConcurrentWithUpdate(t *testing.T) {
	s := NewFileStateStore(filepath.Join(t.TempDir(), "state.json"))
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = s.SnapshotResource("t1")
		}()
		go func() {
			defer wg.Done()
			if err := s.UpdateResource("t1", func(rs *types.ResourceState) { rs.RowsSynced++ }); err != nil {
				t.Errorf("UpdateResource: %v", err)
			}
		}()
	}
	wg.Wait()

	rs, ok := s.SnapshotResource("t1")
	if !ok {
		t.Fatal("expected resource state to exist after updates")
	}
	if rs.RowsSynced != 50 {
		t.Fatalf("RowsSynced = %d, want 50", rs.RowsSynced)
	}
}

func TestSnapshotResourceMissingReturnsFalse(t *testing.T) {
	s := NewFileStateStore("")
	if _, ok := s.SnapshotResource("nope"); ok {
		t.Fatal("expected ok=false for unknown resource on empty store")
	}
}
