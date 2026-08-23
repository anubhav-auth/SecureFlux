package convert

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regression tests for AUDIT.md issue #2: width-specific MySQL types must be
// checked before the generic "INT" substring match.
func TestMapMySQLToPostgresIntegerWidths(t *testing.T) {
	tests := []struct{ name, mysql, wantPg string }{
		{"tinyint boolean", "TINYINT(1)", "BOOLEAN"},
		{"smallint", "SMALLINT", "SMALLINT"},
		{"mediumint", "MEDIUMINT", "INTEGER"},
		{"plain int", "INT", "INTEGER"},
		{"int unsigned", "INT UNSIGNED", "BIGINT"},
		{"bigint", "BIGINT", "BIGINT"},
		{"bigint unsigned", "BIGINT UNSIGNED", "NUMERIC(20,0)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mapMySQLToPostgres(tt.mysql)
			require.NoError(t, err)
			assert.Equal(t, tt.wantPg, got)
		})
	}
}

// Regression tests for AUDIT.md issue #21: declared VARCHAR lengths must be
// preserved, not silently truncated to VARCHAR(255).
func TestMapPostgresToMySQLPreservesVarcharLength(t *testing.T) {
	tests := []struct{ name, pg, want string }{
		{"length preserved", "VARCHAR(120)", "VARCHAR(120)"},
		{"character varying form", "CHARACTER VARYING(64)", "VARCHAR(64)"},
		{"bare varchar widens to TEXT", "VARCHAR", "TEXT"},
		{"weird spacing", "VARCHAR ( 1024 )", "VARCHAR(1024)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mapPostgresToMySQL(tt.pg)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
