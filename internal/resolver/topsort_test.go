package resolver

import (
	"reflect"
	"sort"
	"testing"
)

func TestResolveOrder(t *testing.T) {
	tests := []struct {
		name      string
		tables    map[string][]string
		wantOrder []string
		wantErr   bool
	}{
		{
			name: "Linear Chain",
			tables: map[string][]string{
				"orders":    {"customers"}, // orders depends on customers
				"customers": {},
			},
			wantOrder: []string{"customers", "orders"},
			wantErr:   false,
		},
		{
			name: "Diamond Dependency",
			tables: map[string][]string{
				"A": {},
				"B": {"A"},
				"C": {"A"},
				"D": {"B", "C"},
			},
			// Note: B and C can be in any order relative to each other, but must be after A and before D.
			// Your implementation sorts the queue, so the output is deterministic: A -> B -> C -> D
			wantOrder: []string{"A", "B", "C", "D"},
			wantErr:   false,
		},
		{
			name: "Cycle Detected",
			tables: map[string][]string{
				"A": {"B"},
				"B": {"A"},
			},
			wantOrder: nil,
			wantErr:   true,
		},
		{
			name: "Self Reference",
			tables: map[string][]string{
				"employees": {"employees"}, // Should be ignored/handled
			},
			wantOrder: []string{"employees"},
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveOrder(tt.tables)
			if (err != nil) != tt.wantErr {
				t.Errorf("ResolveOrder() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if !reflect.DeepEqual(got, tt.wantOrder) {
					t.Errorf("ResolveOrder() = %v, want %v", got, tt.wantOrder)
				}
			}
		})
	}
}