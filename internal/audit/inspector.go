package audit

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog/log"
)

type Inspector struct {
	adapter adapter.DBAdapter
	report  *Report
}

func NewInspector(db adapter.DBAdapter, sourceDSN string) *Inspector {
	return &Inspector{
		adapter: db,
		report:  NewReport(sourceDSN),
	}
}

func (i *Inspector) Run(ctx context.Context) error {
	tables, err := i.adapter.GetTables(ctx)
	if err != nil {
		return fmt.Errorf("failed to get tables: %w", err)
	}
	i.report.TablesScanned = len(tables)

	// For MVP audit, we can run sequentially or use a simple worker group.
	// Let's go sequential for simplicity as strictly required by Phase 9 scope,
	// but using the existing cursor logic is efficient.
	
	var totalRows atomic.Int64

	for _, table := range tables {
		log.Info().Str("table", table).Msg("Auditing table")
		
		rows, err := i.adapter.OpenCursor(ctx, table)
		if err != nil {
			log.Error().Err(err).Str("table", table).Msg("Failed to open cursor")
			continue
		}
		defer rows.Close()

		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return err
		}

		// Row iteration
		rowCount := 0
		for rows.Next() {
			rowCount++
			// Helper to scan into interface{}
			values := make([]interface{}, len(cols))
			valuePtrs := make([]interface{}, len(cols))
			for idx := range values {
				valuePtrs[idx] = &values[idx]
			}
			
			if err := rows.Scan(valuePtrs...); err != nil {
				log.Error().Err(err).Msg("Scan error")
				break
			}

			// Analyze columns
			for idx, val := range values {
				if val == nil {
					continue
				}
				if pattern := Match(val); pattern != "" {
					i.report.AddFinding(table, cols[idx], pattern)
				}
			}
		}
		totalRows.Add(int64(rowCount))
		rows.Close() // Close early
	}

	i.report.RowsScanned = totalRows.Load()
	return nil
}

func (i *Inspector) SaveReport(path string) error {
	return i.report.WriteToFile(path)
}