package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/strategy"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestParallelStrategy(t *testing.T) {
	strat := &strategy.ParallelStrategy{}

	t.Run("Metadata", func(t *testing.T) {
		// Parallel overrides Name()
		assert.Equal(t, "parallel", strat.Name())
		// Inherits RequiresMetadata() from Alphabetical
		assert.False(t, strat.RequiresMetadata())
	})

	t.Run("Resolve", func(t *testing.T) {
		// Inherits Alphabetical sorting
		resources := []types.Resource{{Name: "z"}, {Name: "a"}}
		got, err := strat.Resolve(resources, nil)
		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "z"}, got)
	})
}