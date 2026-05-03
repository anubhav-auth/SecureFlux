package planner

import (
	"testing"
	"github.com/stretchr/testify/assert"
)

func TestEstimator_Calculate(t *testing.T) {
	tests := []struct {
		name       string
		totalRows  int64
		avgRowSize int64
		isSQLite   bool
		wantBatch  int
		wantWork   int
	}{
		{
			name:       "Standard SQL small rows",
			totalRows:  1_000_000,
			avgRowSize: 512,
			isSQLite:   false,
			wantBatch:  5000,
			wantWork:   4,
		},
		{
			name:       "Large BLOBs",
			totalRows:  100_000,
			avgRowSize: 100 * 1024, // 100KB
			isSQLite:   false,
			wantBatch:  500,
			wantWork:   4,
		},
		{
			name:       "Huge BLOBs",
			totalRows:  10_000,
			avgRowSize: 1 * 1024 * 1024, // 1MB
			isSQLite:   false,
			wantBatch:  100,
			wantWork:   4,
		},
		{
			name:       "High volume small rows",
			totalRows:  60_000_000,
			avgRowSize: 256,
			isSQLite:   false,
			wantBatch:  5000,
			wantWork:   16,
		},
		{
			name:       "SQLite destination",
			totalRows:  1_000_000,
			avgRowSize: 512,
			isSQLite:   true,
			wantBatch:  5000,
			wantWork:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEstimator(tt.totalRows, tt.avgRowSize, tt.isSQLite)
			got := e.Calculate()
			assert.Equal(t, tt.wantBatch, got.BatchSize)
			assert.Equal(t, tt.wantWork, got.Workers)
			assert.NotEmpty(t, got.RequiredRAM)
			assert.GreaterOrEqual(t, got.RequiredCPU, 2)
			assert.NotEmpty(t, got.EstimatedTime)
		})
	}
}

func TestFormatBytes(t *testing.T) {
	assert.Equal(t, "512 B", formatBytes(512))
	assert.Equal(t, "1.0 KB", formatBytes(1024))
	assert.Equal(t, "1.0 MB", formatBytes(1024*1024))
	assert.Equal(t, "1.0 GB", formatBytes(1024*1024*1024))
}
