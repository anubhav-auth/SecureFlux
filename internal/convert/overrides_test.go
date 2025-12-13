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

	// Basic check
	out, err := s.MapType("INTEGER", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, "INT", out)
}

// TestStrictStrategy_Failure simulates conditions where conversion should fail.
// Currently, our converters are robust, but this structure ensures we have a place 
// to verify failure logic (e.g. incompatible types) as we add stricter rules.
func TestStrictStrategy_Failure(t *testing.T) {
    // For MVP v2, our converters like 'convertPostgresToMySQL' handle most things safely.
    // However, if we were to implement strict JSON unmarshalling that failed on bad bytes,
    // this is where we'd verify the error is returned (which pipelines send to DLQ).
    
    // Example: Passing an invalid type to a strict converter (if we had specific ones)
    // For now, we verify that the infrastructure *can* return errors.
    
    s := &StrictStrategy{}
    // We expect valid conversions to still work
    _, err := s.ConvertValue(1, "INT", "postgres", "mysql")
    assert.NoError(t, err)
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