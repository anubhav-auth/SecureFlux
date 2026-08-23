package pipeline

import (
	"context"
	"errors"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingSource implements adapter.ErrorAwareSource; its producer errors
// after emitting the pre-batches, simulating a mid-stream failure.
type failingSource struct {
	adapter.StreamErrTracker
	batches int
	fail    error
}

func (f *failingSource) Connect(ctx context.Context, config adapter.AdapterConfig) error {
	return nil
}
func (f *failingSource) Close() error { return nil }
func (f *failingSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	return nil, nil
}
func (f *failingSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	return nil, nil
}
func (f *failingSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	return nil, nil
}
func (f *failingSource) Capabilities() adapter.SourceCapabilities {
	return adapter.SourceCapabilities{}
}
func (f *failingSource) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	return &adapter.ResourceEstimate{}, nil
}
func (f *failingSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	out := make(chan *types.GenericBatch, 2)
	go func() {
		defer close(out)
		for i := 0; i < f.batches; i++ {
			select {
			case out <- types.GetBatch():
			case <-ctx.Done():
				return
			}
		}
		f.SetStreamErr(f.fail)
	}()
	return out, nil
}

// Regression test for AUDIT.md issue #14: a mid-stream failure must be
// surfaced via Fetcher.Err(), not silently treated as clean EOF.
func TestFetcherSurfacesMidStreamError(t *testing.T) {
	boom := errors.New("connection reset mid-stream")
	src := &failingSource{batches: 2, fail: boom}
	f := NewFetcher(src, 1, 4)

	ctx := context.Background()
	out := f.Start(ctx, "t1", nil)
	for range out { // drain — must not count batches as success signal
	}

	err := f.Err()
	require.Error(t, err)
	assert.ErrorIs(t, err, boom)
}

// A source whose StreamBatches call itself fails is reported immediately.
func TestFetcherSurfacesStartError(t *testing.T) {
	src := &startFailSource{err: errors.New("permission denied")}
	f := NewFetcher(src, 1, 4)

	out := f.Start(context.Background(), "t1", nil)
	for range out {
	}

	err := f.Err()
	require.Error(t, err)
	assert.ErrorIs(t, err, src.err)
}

type startFailSource struct {
	failingSource
	err error
}

func (s *startFailSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	return nil, s.err
}
