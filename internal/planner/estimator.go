package planner

import (
	"fmt"
	"time"
)

type ConfigEstimate struct {
	BatchSize     int
	Workers       int
	RequiredRAM   string // e.g. "2GB"
	RequiredCPU   int    // Cores
	EstimatedTime string // e.g. "1h 20m"
	TotalRows     int64
	AvgRowSize    int64
}

type Estimator struct {
	TotalRows  int64
	AvgRowSize int64
	IsSQLite   bool
}

func NewEstimator(totalRows int64, avgRowSize int64, isSQLite bool) *Estimator {
	return &Estimator{
		TotalRows:  totalRows,
		AvgRowSize: avgRowSize,
		IsSQLite:   isSQLite,
	}
}

func (e *Estimator) Calculate() ConfigEstimate {
	est := ConfigEstimate{
		TotalRows:  e.TotalRows,
		AvgRowSize: e.AvgRowSize,
	}

	// 1. Determine Batch Size
	est.BatchSize = 5000
	if e.AvgRowSize > 50*1024 { // > 50KB
		est.BatchSize = 500
	}
	if e.AvgRowSize > 500*1024 { // > 500KB
		est.BatchSize = 100
	}

	// 2. Determine Workers
	est.Workers = 4
	if e.TotalRows > 10_000_000 && e.AvgRowSize < 10*1024 {
		est.Workers = 8
	}
	if e.TotalRows > 50_000_000 {
		est.Workers = 16
	}

	if e.IsSQLite {
		est.Workers = 1
	}

	// 3. Memory Requirement (RAM)
	// Formula: Base (256MB) + ((Workers * 8 * BatchSize * (AvgRowSize + 1024)) * 2.5)
	// 8 represents in-flight pipeline buffers.
	// 2.5 represents GC overhead and map allocation bloat.
	// 1024 represents minimum map[string]interface{} overhead per row.
	rawBytes := int64(est.Workers) * 8 * int64(est.BatchSize) * (e.AvgRowSize + 1024)
	ramBytes := int64(256*1024*1024) + int64(float64(rawBytes)*2.5)

	est.RequiredRAM = formatBytes(ramBytes)

	// 4. CPU Requirement
	est.RequiredCPU = est.Workers / 2
	if est.RequiredCPU < 2 {
		est.RequiredCPU = 2
	}

	// 5. Estimated Time
	// Throughput (rows/sec) = Workers * (20,000 / MAX(1, AvgRowSize / 1024))
	rowSizeFactor := float64(e.AvgRowSize) / 1024.0
	if rowSizeFactor < 1.0 {
		rowSizeFactor = 1.0
	}

	throughput := float64(est.Workers) * (20000.0 / rowSizeFactor)
	if throughput > 50000 {
		throughput = 50000
	}

	if throughput > 0 {
		seconds := float64(e.TotalRows) / throughput
		est.EstimatedTime = formatDuration(time.Duration(seconds) * time.Second)
	} else {
		est.EstimatedTime = "Unknown"
	}

	return est
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	if d < time.Minute {
		return "Less than 1m"
	}
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
