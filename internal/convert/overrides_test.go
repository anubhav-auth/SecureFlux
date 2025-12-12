package convert

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAutoStrategy_Overrides(t *testing.T) {
	s := NewAutoStrategy()

	// 1. Default Behavior (JSONB -> LONGTEXT for MySQL)
	def, err := s.MapType("JSONB", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, "LONGTEXT", def)

	// 2. Apply Override (JSONB -> JSON)
	s.SetOverride("postgres", "mysql", "JSONB", "JSON")

	// 3. Verify Override
	overridden, err := s.MapType("JSONB", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, "JSON", overridden)

	// 4. Verify other types unaffected
	intType, err := s.MapType("INTEGER", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, "INT", intType)
}

func TestStrictStrategy(t *testing.T) {
	s := &StrictStrategy{}

	// Basic check - Strict currently delegates to the same logic as Auto 
	// but passes strict=true. 
	// (Note: In a full impl, strict would fail on lossy conversions like float->int 
	// or missing map types. For MVP, we verify it executes).
	
	out, err := s.MapType("INTEGER", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, "INT", out)
}

func TestMySQLToPostgres_Mapping(t *testing.T) {
	s := NewAutoStrategy()

	tests := []struct {
		in  string
		out string
	}{
		{"INT", "INTEGER"},
		{"TINYINT(1)", "BOOLEAN"},
		{"VARCHAR(255)", "TEXT"},
		{"DATETIME", "TIMESTAMP"},
	}

	for _, tt := range tests {
		got, err := s.MapType(tt.in, "mysql", "postgres")
		assert.NoError(t, err)
		assert.Equal(t, tt.out, got)
	}
}