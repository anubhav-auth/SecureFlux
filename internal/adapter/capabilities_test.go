package adapter

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCapabilityMatcher_MatchCapabilities(t *testing.T) {
	matcher := CapabilityMatcher{}

	tests := []struct {
		name     string
		src      SourceCapabilities
		dest     DestinationCapabilities
		wantWarn []string
	}{
		{
			name: "Compatible SQL to SQL",
			src:  SourceCapabilities{HasSchema: true, HasDependencies: true},
			dest: DestinationCapabilities{RequiresSchema: true, SupportsTransactions: true},
			wantWarn: []string{},
		},
		{
			name: "Schema-less Source to Schema-required Dest",
			// e.g. MongoDB -> MySQL
			src:  SourceCapabilities{HasSchema: false},
			dest: DestinationCapabilities{RequiresSchema: true, SupportsTransactions: true},
			wantWarn: []string{
				"Destination requires schema but source is schema-less. Ensure tables exist or mappings are exhaustive.",
			},
		},
		{
			name: "Dest without Transactions",
			// e.g. Postgres -> MongoDB (v2.0 implementation without multi-doc txns)
			src:  SourceCapabilities{HasSchema: true},
			dest: DestinationCapabilities{SupportsTransactions: false},
			wantWarn: []string{
				"Destination does not support transactions. Batch failures may result in partial data writes.",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := matcher.MatchCapabilities(tt.src, tt.dest)
			assert.Equal(t, tt.wantWarn, report.Warnings)
		})
	}
}