package strategy

import (
	"fmt"
	"sort"

	"github.com/anubhav-auth/synq/internal/types"
)

type TopologicalSortStrategy struct{}

func (s *TopologicalSortStrategy) Name() string {
	return "topological"
}

func (s *TopologicalSortStrategy) RequiresMetadata() bool {
	return true
}

func (s *TopologicalSortStrategy) Validate(resources []types.Resource, deps []types.Dependency) error {
	// Basic validation could go here, but Resolve handles cycles
	return nil
}

func (s *TopologicalSortStrategy) Resolve(resources []types.Resource, deps []types.Dependency) ([]string, error) {
	// Map resource names for quick lookup and existence check
	resourceMap := make(map[string]bool)
	for _, r := range resources {
		resourceMap[r.Name] = true
	}

	// 1. Build Graph
	// inDegree: how many dependencies a resource has
	inDegree := make(map[string]int)
	// adj: dependency -> [dependents] (reverse graph)
	adj := make(map[string][]string)

	// Initialize inDegree for all known resources
	for _, r := range resources {
		inDegree[r.Name] = 0
	}

	for _, d := range deps {
		// Skip if resources don't exist in the current set (e.g. filtered out)
		if !resourceMap[d.From] || !resourceMap[d.To] {
			continue
		}
		
		// Self-reference check: ignore for sorting
		if d.From == d.To {
			continue
		}

		// From depends on To. So To must come before From.
		// Edge in topological sort graph: To -> From
		adj[d.To] = append(adj[d.To], d.From)
		inDegree[d.From]++
	}

	// 2. Initialize Queue (Nodes with 0 in-degree)
	queue := make([]string, 0)
	for name, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, name)
		}
	}
	sort.Strings(queue) // Deterministic initial order

	// 3. Process
	var result []string
	processedCount := 0

	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]

		result = append(result, u)
		processedCount++

		for _, v := range adj[u] {
			inDegree[v]--
			if inDegree[v] == 0 {
				queue = append(queue, v)
			}
		}
		sort.Strings(queue) // Deterministic processing order
	}

	// 4. Cycle Detection
	// Only count resources that were actually in the map
	if processedCount != len(resourceMap) {
		return nil, fmt.Errorf("dependency cycle detected. Processed %d/%d resources. Check circular dependencies", processedCount, len(resourceMap))
	}

	return result, nil
}