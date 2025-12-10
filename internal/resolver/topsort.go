package resolver

import (
	"fmt"
	"sort"
	"strings"
)

// TableNode represents a table in the dependency graph
type TableNode struct {
	Name         string
	Dependencies []string // Tables this table depends on (Foreign Keys point TO these)
}

// ResolveOrder computes the migration order using Kahn's Algorithm.
// It returns a slice of table names in the order they should be migrated.
func ResolveOrder(tables map[string][]string) ([]string, error) {
	// 1. Build the graph
	// inDegree tracks how many dependencies each table has (incoming edges in dependency graph)
	inDegree := make(map[string]int)
	// adj maps a table to the tables that depend on IT (reverse of FK direction)
	// If A depends on B (A has FK to B), then graph is B -> A.
	// We must migrate B first.
	adj := make(map[string][]string)

	// Initialize inDegree for all tables to 0
	for table := range tables {
		inDegree[table] = 0
	}

	for table, deps := range tables {
		for _, dep := range deps {
			// If a table refers to itself (self-referencing FK), we ignore it for sorting purposes
			// providing the DB supports deferred constraints or we insert strictly.
			// For MVP, simplistic handling: ignore self-refs in sort.
			if table == dep {
				continue
			}
			
			// If table A depends on dep B, then B must come before A.
			// Edge: B -> A
			adj[dep] = append(adj[dep], table)
			inDegree[table]++
		}
	}

	// 2. Initialize Queue with nodes having 0 in-degree (no dependencies)
	queue := make([]string, 0)
	for table, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, table)
		}
	}

	// Deterministic output: sort the queue alphabetically
	sort.Strings(queue)

	// 3. Process Queue
	var result []string
	processedCount := 0

	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]

		result = append(result, u)
		processedCount++

		// Decrease in-degree of neighbors
		for _, v := range adj[u] {
			inDegree[v]--
			if inDegree[v] == 0 {
				queue = append(queue, v)
			}
		}
		
		// Keep queue sorted for deterministic behavior
		sort.Strings(queue)
	}

	// 4. Check for Cycles
	if processedCount != len(tables) {
		return nil, fmt.Errorf("dependency cycle detected. Processed %d/%d tables. Check for circular foreign keys", processedCount, len(tables))
	}

	return result, nil
}