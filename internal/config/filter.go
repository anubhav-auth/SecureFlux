// internal/config/filter.go
package config

import (
	"path/filepath"
)

// AUDIT FIX (dedup): single implementation of include/exclude table
// filtering. Previously duplicated in orchestrator and cli/plan.

func FilterTables(allTables []string, filter TableFilter) []string {
	var selected []string
	if len(filter.Include) > 0 {
		for _, table := range allTables {
			matched := false
			for _, pattern := range filter.Include {
				if match, _ := filepath.Match(pattern, table); match {
					matched = true
					break
				}
			}
			if matched {
				selected = append(selected, table)
			}
		}
	} else {
		selected = allTables
	}

	if len(filter.Exclude) > 0 {
		var finalSelection []string
		for _, table := range selected {
			excluded := false
			for _, pattern := range filter.Exclude {
				if match, _ := filepath.Match(pattern, table); match {
					excluded = true
					break
				}
			}
			if !excluded {
				finalSelection = append(finalSelection, table)
			}
		}
		return finalSelection
	}
	return selected
}
