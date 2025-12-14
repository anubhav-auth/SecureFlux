package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/strategy"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestTopologicalSort(t *testing.T) {
	strat := &strategy.TopologicalSortStrategy{}

	tests := []struct {
		name      string
		resources []types.Resource
		deps      []types.Dependency
		wantOrder []string
		wantErr   bool
	}{
		{
			name: "Linear Chain",
			resources: []types.Resource{
				{Name: "orders"}, {Name: "users"}, {Name: "items"},
			},
			deps: []types.Dependency{
				{From: "orders", To: "users", Type: "fk"}, // Orders depends on Users
				{From: "items", To: "orders", Type: "fk"}, // Items depends on Orders
			},
			// Execution Order: Users -> Orders -> Items
			wantOrder: []string{"users", "orders", "items"},
			wantErr:   false,
		},
		{
			name: "Circular Dependency",
			resources: []types.Resource{
				{Name: "a"}, {Name: "b"},
			},
			deps: []types.Dependency{
				{From: "a", To: "b", Type: "fk"},
				{From: "b", To: "a", Type: "fk"},
			},
			wantOrder: nil,
			wantErr:   true,
		},
		{
			name: "Independent Tables",
			resources: []types.Resource{
				{Name: "z"}, {Name: "a"},
			},
			deps:      []types.Dependency{},
			wantOrder: []string{"a", "z"}, // Alphabetical fallback for deterministic output
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := strat.Resolve(tt.resources, tt.deps)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantOrder, got)
			}
		})
	}
}