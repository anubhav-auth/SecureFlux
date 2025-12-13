// tests/integration/type_mapping_test.go
package integration

import (
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/stretchr/testify/assert"
)

func TestCrossSystemTypeConversion(t *testing.T) {
	// Verify that the conversion logic correctly handles data between our known Docker containers
	// (Simulated logic verification)

	strategy, err := convert.Get("auto")
	assert.NoError(t, err)

	t.Run("Postgres Row to MySQL", func(t *testing.T) {
		// Source: Postgres
		// Data: map[string]any (GenericRecord.Data)
		row := map[string]interface{}{
			"id":         100,
			"is_active":  true,
			"properties": map[string]interface{}{"color": "red"}, // JSONB
			"created_at": time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC),
		}

		// Convert 'is_active' (Boolean -> TinyInt)
		val, err := strategy.ConvertValue(row["is_active"], "BOOLEAN", "postgres", "mysql")
		assert.NoError(t, err)
		assert.Equal(t, 1, val)

		// Convert 'properties' (Map -> String)
		val, err = strategy.ConvertValue(row["properties"], "JSONB", "postgres", "mysql")
		assert.NoError(t, err)
		assert.IsType(t, "", val)
		assert.Contains(t, val.(string), "red")
	})
}