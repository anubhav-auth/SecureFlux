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
	// 1. Discover Resources (Tables, Collections, etc.)
	log.Info().Msg("Discovering resources...")
	resources, err := i.adapter.DiscoverResources(ctx)
	if err != nil {
		return fmt.Errorf("failed to discover resources: %w", err)
	}
	i.report.TablesScanned = len(resources)
	log.Info().Int("count", len(resources)).Msg("Resources found")

	var totalRows atomic.Int64

	// 2. Iterate over every resource found
	for _, res := range resources {
		log.Info().Str("resource", res.Name).Msg("Auditing resource")

		// 3. Stream data using the universal v2 streaming interface
		// Use a reasonable batch size for auditing (e.g., 1000)
		stream, err := i.adapter.StreamBatches(ctx, res.Name, 1000)
		if err != nil {
			log.Error().Err(err).Str("resource", res.Name).Msg("Failed to start stream")
			continue
		}

		rowCount := 0
		
		// 4. Process GenericBatches
		for batch := range stream {
			for _, record := range batch.Records {
				rowCount++
				
				// Inspect every field in the GenericRecord data map
				for col, val := range record.Data {
					if val == nil {
						continue
					}
					
					// Match against PII patterns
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