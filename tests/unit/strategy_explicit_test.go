package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/strategy"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestExplicitOrderStrategy(t *testing.T) {
	t.Run("Constructor and Metadata", func(t *testing.T) {
		strat := strategy.NewExplicitOrderStrategy([]string{"a"})
		assert.Equal(t, "explicit", strat.Name())
		assert.False(t, strat.RequiresMetadata())
	})

	t.Run("Validate", func(t *testing.T) {
		// Error case: Empty order
		stratErr := strategy.NewExplicitOrderStrategy([]string{})
		err := stratErr.Validate(nil, nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "requires a non-empty resource_order")

		// Success case
		stratOk := strategy.NewExplicitOrderStrategy([]string{"a"})
		assert.NoError(t, stratOk.Validate(nil, nil))
	})

	t.Run("Resolve", func(t *testing.T) {
		// Config defines 'items' -> 'users'
		// Resources has 'users', 'items', 'orders'
		// Expect: 'items', 'users' (orders ignored, preserved order from config)
		strat := strategy.NewExplicitOrderStrategy([]string{"items", "users"})
		resources := []types.Resource{
			{Name: "users"}, {Name: "orders"}, {Name: "items"},
		}

		got, err := strat.Resolve(resources, nil)
		assert.NoError(t, err)
		assert.Equal(t, []string{"items", "users"}, got)

		// Case: Config has resource that doesn't exist in input
		strat2 := strategy.NewExplicitOrderStrategy([]string{"users", "ghost"})
		got2, err2 := strat2.Resolve(resources, nil)
		assert.NoError(t, err2)
		assert.Equal(t, []string{"users"}, got2)
	})
}