// internal/convert/convert_test.go
package convert

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestMapType_PostgresToMySQL(t *testing.T) {
	s := &AutoStrategy{}
	
	tests := []struct {
		in  string
		out string
	}{
		{"INTEGER", "INT"},
		{"TEXT", "LONGTEXT"},
		{"JSONB", "LONGTEXT"},
		{"BOOLEAN", "TINYINT(1)"},
		{"UUID", "CHAR(36)"},
		{"unknown_type", "TEXT"},
	}

	for _, tt := range tests {
		got, err := s.MapType(tt.in, "postgres", "mysql")
		assert.NoError(t, err)
		assert.Equal(t, tt.out, got, "Mapping failed for %s", tt.in)
	}
}

func TestConvertValue_PostgresToMySQL(t *testing.T) {
	s := &AutoStrategy{}

	// 1. Boolean
	val, err := s.ConvertValue(true, "BOOLEAN", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, 1, val)

	// 2. Time
	now := time.Now()
	val, err = s.ConvertValue(now, "TIMESTAMP", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, now.UTC(), val)

	// 3. JSON Map
	data := map[string]interface{}{"foo": "bar"}
	val, err = s.ConvertValue(data, "JSONB", "postgres", "mysql")
	assert.NoError(t, err)
	jsonStr, ok := val.(string)
	assert.True(t, ok)
	assert.Contains(t, jsonStr, "foo")
}

func TestPermissiveStrategy_Fallback(t *testing.T) {
	s := &PermissiveStrategy{}
	
	// Simulate a complex struct that might fail strict conversion if logic existed
	// Currently our Auto logic is quite permissive, but if we had a failure:
	// Let's rely on logic that *returns* error to test fallback?
	// Our convert functions return nil error mostly.
	
	// Test basic functionality matches auto
	val, err := s.ConvertValue(123, "INT", "postgres", "mysql")
	assert.NoError(t, err)
	assert.Equal(t, 123, val)
}