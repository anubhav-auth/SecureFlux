package audit

import (
	"encoding/json"
	"os"
	"time"
)

type Finding struct {
	Table        string      `json:"table"`
	Column       string      `json:"column"`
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
	ScannedAt       time.Time     `json:"scanned_at"`
	Source          string        `json:"source"`
	TablesScanned   int           `json:"tables_scanned"`
	RowsScanned     int64         `json:"rows_scanned"`
	Findings        []*Finding    `json:"findings"`
	RiskSummary     RiskSummary   `json:"risk_summary"`
	findingsTracker map[string]*Finding
}

func NewReport(sourceDSN string) *Report {
	return &Report{
		ScannedAt:       time.Now(),
		Source:          sourceDSN,
		Findings:        make([]*Finding, 0),
		findingsTracker: make(map[string]*Finding),
	}
}

// AddFinding increments the count for a specific table/col/pattern
func (r *Report) AddFinding(table, col string, pattern PatternType) {
	key := table + "|" + col + "|" + string(pattern)
	
	if f, exists := r.findingsTracker[key]; exists {
		f.Occurrences++
	} else {
		f := &Finding{
			Table:       table,
			Column:      col,
			Pattern:     pattern,
			Occurrences: 1,
			SampleFormat: getSampleFormat(pattern),
		}
		r.findingsTracker[key] = f
		r.Findings = append(r.Findings, f)
	}
}

func (r *Report) Finalize() {
	// Calculate Risk Summary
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
	f, err := os.Create(path)
	if err != nil {
		return err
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