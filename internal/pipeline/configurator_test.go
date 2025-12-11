package pipeline

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/config"
	"github.com/stretchr/testify/assert"
)

func TestPipelineConfigurator_Configure(t *testing.T) {
	pc := NewPipelineConfigurator()
	baseConfig := &config.Config{
		BatchSize: 1000,
		Workers:   4,
	}

	tests := []struct {
		name     string
		src      adapter.SourceCapabilities
		dest     adapter.DestinationCapabilities
		wantPlan PipelineConfig
	}{
		{
			name: "Standard SQL to SQL",
			src: adapter.SourceCapabilities{
				HasDependencies:      true,
				SupportsParallelRead: false,
			},
			dest: adapter.DestinationCapabilities{
				SupportsTransactions: true,
			},
			wantPlan: PipelineConfig{
				DependencyStrategy: "topological",
				UseTransactions:    true,
				ParallelResources:  false,
				BatchSize:          1000,
				Workers:            4,
			},
		},
		{
			name: "NoSQL to SQL (MongoDB to MySQL)",
			src: adapter.SourceCapabilities{
				HasDependencies:      false,
				SupportsParallelRead: true,
			},
			dest: adapter.DestinationCapabilities{
				SupportsTransactions: true,
			},
			wantPlan: PipelineConfig{
				DependencyStrategy: "alphabetical", // No FKs, sort by name
				UseTransactions:    true,
				ParallelResources:  true, // Safe to run in parallel!
				BatchSize:          1000,
				Workers:            4,
			},
		},
		{
			name: "SQL to NoSQL (Postgres to MongoDB)",
			src: adapter.SourceCapabilities{
				HasDependencies:      true,
				SupportsParallelRead: false,
			},
			dest: adapter.DestinationCapabilities{
				SupportsTransactions: false, // MongoDB multi-doc txns often disabled/complex
			},
			wantPlan: PipelineConfig{
				DependencyStrategy: "topological", // Still need ordering for logic
				UseTransactions:    false,
				ParallelResources:  false,
				BatchSize:          1000,
				Workers:            4,
			},
		},
		{
			name: "CSV to SQL (Files)",
			src: adapter.SourceCapabilities{
				HasDependencies:      false,
				SupportsParallelRead: true, // Read files concurrently
			},
			dest: adapter.DestinationCapabilities{
				SupportsTransactions: true,
			},
			wantPlan: PipelineConfig{
				DependencyStrategy: "alphabetical",
				UseTransactions:    true,
				ParallelResources:  true,
				BatchSize:          1000,
				Workers:            4,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pc.Configure(tt.src, tt.dest, baseConfig)
			assert.Equal(t, tt.wantPlan, got)
		})
	}
}

func TestPipelineConfigurator_SafetyDefaults(t *testing.T) {
	pc := NewPipelineConfigurator()
	// Config with zeroes
	zeroConfig := &config.Config{BatchSize: 0, Workers: 0}

	plan := pc.Configure(adapter.SourceCapabilities{}, adapter.DestinationCapabilities{}, zeroConfig)

	assert.Equal(t, 5000, plan.BatchSize, "Should default batch size to 5000")
	assert.Equal(t, 1, plan.Workers, "Should default workers to 1")
}