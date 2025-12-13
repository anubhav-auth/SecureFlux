package strategy

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestStrategies(t *testing.T) {
	resources := []types.Resource{
		{Name: "users"},
		{Name: "orders"},
		{Name: "payments"},
	}

	// users -> orders -> payments
	deps := []types.Dependency{
		{From: "orders", To: "users"},    // orders depends on users
		{From: "payments", To: "orders"}, // payments depends on orders
	}

	t.Run("Topological", func(t *testing.T) {
		s := &TopologicalSortStrategy{}
		order, err := s.Resolve(resources, deps)
		assert.NoError(t, err)
		assert.Equal(t, []string{"users", "orders", "payments"}, order)
	})

	t.Run("Topological Cycle", func(t *testing.T) {
		s := &TopologicalSortStrategy{}
		cycleDeps := []types.Dependency{
			{From: "a", To: "b"},
			{From: "b", To: "a"},
		}
		res := []types.Resource{{Name: "a"}, {Name: "b"}}
		_, err := s.Resolve(res, cycleDeps)
		assert.Error(t, err)
	})

	t.Run("Alphabetical", func(t *testing.T) {
		s := &AlphabeticalStrategy{}
		// Input unsorted
		unsorted := []types.Resource{{Name: "b"}, {Name: "a"}}
		order, err := s.Resolve(unsorted, nil)
		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, order)
	})

	t.Run("Explicit", func(t *testing.T) {
		s := NewExplicitOrderStrategy([]string{"payments", "users"})
		order, err := s.Resolve(resources, nil)
		assert.NoError(t, err)
		// Should only return requested valid resources
		assert.Equal(t, []string{"payments", "users"}, order)
	})

	t.Run("NoOrder", func(t *testing.T) {
		s := &NoOrderStrategy{}
		order, err := s.Resolve(resources, nil)
		assert.NoError(t, err)
		// Should match input order exactly
		assert.Equal(t, []string{"users", "orders", "payments"}, order)
	})
}