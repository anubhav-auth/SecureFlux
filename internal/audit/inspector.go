package audit

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog/log"
)

type Inspector struct {
	adapter adapter.SourceAdapter
	report  *Report
}

func NewInspector(src adapter.SourceAdapter, sourceDSN string) *Inspector {
	return &Inspector{
		adapter: src,
		report:  NewReport(sourceDSN),
	}
}

func (i *Inspector) Run(ctx context.Context) error {
	// 1. Discover Resources
	log.Info().Msg("Discovering resources...")
	resources, err := i.adapter.DiscoverResources(ctx)
	if err != nil {
		return fmt.Errorf("failed to discover resources: %w", err)
	}
	i.report.TablesScanned = len(resources)
	log.Info().Int("count", len(resources)).Msg("Resources found")

	var totalRows atomic.Int64

	// 2. Iterate over every resource
	for _, res := range resources {
		log.Info().Str("resource", res.Name).Msg("Auditing resource")

		// 3. Stream data (using batch size 1000 for efficiency)
		stream, err := i.adapter.StreamBatches(ctx, res.Name, 1000, nil)
		if err != nil {
			log.Error().Err(err).Str("resource", res.Name).Msg("Failed to start stream")
			continue
		}

		rowCount := 0
		
		// 4. Process Batches
		for batch := range stream {
			for _, record := range batch.Records {
				rowCount++
				
				// FLATTEN nested structures to reach deep fields (e.g. payment.card)
				flatData := make(map[string]interface{})
				flatten(record.Data, "", flatData)

				// Inspect every flattened field
				for col, val := range flatData {
					if val == nil {
						continue
					}
					
					if pattern := Match(val); pattern != "" {
						i.report.AddFinding(res.Name, col, pattern)
					}
				}
			}
		}
		
		totalRows.Add(int64(rowCount))
		log.Debug().Str("resource", res.Name).Int("rows", rowCount).Msg("Resource scan complete")
	}

	i.report.RowsScanned = totalRows.Load()
	return nil
}

func (i *Inspector) SaveReport(path string) error {
	return i.report.WriteToFile(path)
}

// flatten recursively converts nested maps and arrays into dot-notation keys.
// e.g., { "payment": { "card": "123" } } -> { "payment.card": "123" }
// e.g., { "users": ["a", "b"] } -> { "users[0]": "a", "users[1]": "b" }
func flatten(data map[string]interface{}, prefix string, result map[string]interface{}) {
	for k, v := range data {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}

		switch child := v.(type) {
		case map[string]interface{}:
			flatten(child, key, result)
		case []interface{}:
			for i, item := range child {
				arrayKey := fmt.Sprintf("%s[%d]", key, i)
				if nestedMap, ok := item.(map[string]interface{}); ok {
					flatten(nestedMap, arrayKey, result)
				} else {
					result[arrayKey] = item
				}
			}
		default:
			result[key] = v
		}
	}
}