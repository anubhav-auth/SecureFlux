// internal/reporter/reporter.go
package reporter

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// TableStat captures statistics for a single table migration.
type TableStat struct {
	Name            string  `json:"name"`
	RowsRead        int64   `json:"rows_read"`
	RowsWritten     int64   `json:"rows_written"`
	RowsFailed      int64   `json:"rows_failed"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// SummaryReport represents the final JSON output.
type SummaryReport struct {
	Status          string      `json:"status"`
	StartedAt       time.Time   `json:"started_at"`
	CompletedAt     time.Time   `json:"completed_at"`
	DurationSeconds float64     `json:"duration_seconds"`
	Source          string      `json:"source"`
	Destination     string      `json:"destination"`
	Tables          []TableStat `json:"tables"`
	Totals          Totals      `json:"totals"`
	DLQFile         string      `json:"dlq_file,omitempty"`
	ExitCode        int         `json:"exit_code"`
}

type Totals struct {
	RowsRead    int64   `json:"rows_read"`
	RowsWritten int64   `json:"rows_written"`
	RowsFailed  int64   `json:"rows_failed"`
	FailureRate float64 `json:"failure_rate"`
}

type Reporter struct {
	mu     sync.Mutex
	report SummaryReport
}

func NewReporter(source, dest, dlqPath string) *Reporter {
	return &Reporter{
		report: SummaryReport{
			Status:      "running",
			StartedAt:   time.Now(),
			Source:      source,
			Destination: dest,
			Tables:      make([]TableStat, 0),
			DLQFile:     dlqPath,
		},
	}
}

func (r *Reporter) AddTableStat(stat TableStat) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.report.Tables = append(r.report.Tables, stat)
}

func (r *Reporter) Finalize(outputPath string, exitCode int) error {
	// AUDIT FIX #30: mutate under the lock, then release it BEFORE file I/O —
	// holding the mutex across disk writes blocked concurrent AddTableStat
	// callers for the entire encode duration.
	r.mu.Lock()

	r.report.CompletedAt = time.Now()
	r.report.DurationSeconds = r.report.CompletedAt.Sub(r.report.StartedAt).Seconds()
	r.report.ExitCode = exitCode

	// Calculate Totals
	var totalRead, totalWritten, totalFailed int64
	for _, t := range r.report.Tables {
		totalRead += t.RowsRead
		totalWritten += t.RowsWritten
		totalFailed += t.RowsFailed
	}
	r.report.Totals.RowsRead = totalRead
	r.report.Totals.RowsWritten = totalWritten
	r.report.Totals.RowsFailed = totalFailed

	if totalRead > 0 {
		r.report.Totals.FailureRate = float64(totalFailed) / float64(totalRead)
	}

	if exitCode == 0 {
		if totalFailed > 0 {
			r.report.Status = "completed_with_warnings"
		} else {
			r.report.Status = "completed"
		}
	} else {
		r.report.Status = "failed"
	}

	// Snapshot for serialization outside the lock.
	final := r.report
	final.Tables = make([]TableStat, len(r.report.Tables))
	copy(final.Tables, r.report.Tables)
	r.mu.Unlock()

	// Write to file (also 0600: reports may contain masked-but-identifying data)
	file, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("failed to create report file: %w", err)
	}
	defer file.Close()

	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	return enc.Encode(final)
}