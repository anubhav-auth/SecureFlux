package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/strategy"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestNoOrderStrategy(t *testing.T) {
	strat := &strategy.NoOrderStrategy{}

	t.Run("Metadata", func(t *testing.T) {
		assert.Equal(t, "none", strat.Name())
		assert.False(t, strat.RequiresMetadata())
	})

	t.Run("Validate", func(t *testing.T) {
		assert.NoError(t, strat.Validate(nil, nil))
	})

	t.Run("Resolve", func(t *testing.T) {
		// Should preserve input order exactly
		resources := []types.Resource{
			{Name: "b"}, {Name: "a"}, {Name: "c"},
		}
		got, err := strat.Resolve(resources, nil)
		assert.NoError(t, err)
		assert.Equal(t, []string{"b", "a", "c"}, got)
	})
}