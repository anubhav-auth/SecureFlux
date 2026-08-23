package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/anubhav-auth/synq/internal/dsn"
)

type Finding struct {
	Resource     string      `json:"resource"` // Renamed from 'Table' for v2 compatibility
	Column       string      `json:"column"`   // Can be a column or a JSON field key
	Pattern      PatternType `json:"pattern"`
	Occurrences  int64       `json:"occurrences"`
	SampleFormat string      `json:"sample_format"` // e.g., "***@***.com"
}

type RiskSummary struct {
	High   int `json:"high"`   // SSN, Credit Card
	Medium int `json:"medium"` // Email, Phone
	Low    int `json:"low"`
}

type Report struct {
	ScannedAt       time.Time   `json:"scanned_at"`
	Source          string      `json:"source"`
	TablesScanned   int         `json:"resources_scanned"` // Renamed json key
	RowsScanned     int64       `json:"rows_scanned"`
	Findings        []*Finding  `json:"findings"`
	RiskSummary     RiskSummary `json:"risk_summary"`
	findingsTracker map[string]*Finding
}

func NewReport(sourceDSN string) *Report {
	// AUDIT FIX #19: sanitize at the API boundary so a raw DSN can never
	// reach the serialized report, even if a caller forgets to mask.
	return &Report{
		ScannedAt:       time.Now(),
		Source:          dsn.Mask(sourceDSN),
		Findings:        make([]*Finding, 0),
		findingsTracker: make(map[string]*Finding),
	}
}

// AddFinding increments the count for a specific resource/col/pattern
func (r *Report) AddFinding(resource, col string, pattern PatternType) {
	// Create a unique key for aggregation
	key := resource + "|" + col + "|" + string(pattern)

	if f, exists := r.findingsTracker[key]; exists {
		f.Occurrences++
	} else {
		f := &Finding{
			Resource:     resource,
			Column:       col,
			Pattern:      pattern,
			Occurrences:  1,
			SampleFormat: getSampleFormat(pattern),
		}
		r.findingsTracker[key] = f
		r.Findings = append(r.Findings, f)
	}
}

func (r *Report) Finalize() {
	// Calculate Risk Summary
	r.RiskSummary = RiskSummary{} // Reset
	for _, f := range r.Findings {
		switch f.Pattern {
		case PatternSSN, PatternCreditCard:
			r.RiskSummary.High++
		case PatternEmail, PatternPhone:
			r.RiskSummary.Medium++
		default:
			r.RiskSummary.Low++
		}
	}
}

func (r *Report) WriteToFile(path string) error {
	r.Finalize()
	// AUDIT FIX #20: 0600 — os.Create defaults to world-readable 0666.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("creating report file: %w", err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func getSampleFormat(p PatternType) string {
	switch p {
	case PatternEmail:
		return "***@***.com"
	case PatternPhone:
		return "(XXX) XXX-XXXX"
	case PatternSSN:
		return "XXX-XX-XXXX"
	case PatternCreditCard:
		return "XXXX-XXXX-XXXX-XXXX"
	default:
		return "REDACTED"
	}
}
