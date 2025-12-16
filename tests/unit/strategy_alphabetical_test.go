package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/strategy"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestAlphabeticalStrategy(t *testing.T) {
	strat := &strategy.AlphabeticalStrategy{}

	t.Run("Metadata", func(t *testing.T) {
		assert.Equal(t, "alphabetical", strat.Name())
		assert.False(t, strat.RequiresMetadata())
	})

	t.Run("Validate", func(t *testing.T) {
		assert.NoError(t, strat.Validate(nil, nil))
	})

	t.Run("Resolve", func(t *testing.T) {
		// Unsorted input
		resources := []types.Resource{
			{Name: "zebra"}, {Name: "apple"}, {Name: "mango"},
		}
		
		got, err := strat.Resolve(resources, nil)
		assert.NoError(t, err)
		assert.Equal(t, []string{"apple", "mango", "zebra"}, got)
		
		// Empty input
		gotEmpty, errEmpty := strat.Resolve(nil, nil)
		assert.NoError(t, errEmpty)
		assert.Equal(t, []string{}, gotEmpty)
	})
}