package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/stretchr/testify/assert"
)

func TestDest_SQLite(t *testing.T) {
	strat := convert.NewAutoStrategy()

	t.Run("From Standard SQL (Postgres/MySQL)", func(t *testing.T) {
		// Type: Boolean -> SQLite Integer (0/1)
		got, err := strat.MapType("BOOLEAN", "postgres", "sqlite")
		assert.NoError(t, err)
		assert.Equal(t, "INTEGER", got)

		// Type: JSONB -> SQLite TEXT
		got2, err := strat.MapType("JSONB", "postgres", "sqlite")
		assert.NoError(t, err)
		assert.Equal(t, "TEXT", got2)

		// Value: Passthrough (SQLite driver handles basic Go types)
		val, err := strat.ConvertValue(true, "BOOL", "postgres", "sqlite")
		assert.NoError(t, err)
		assert.Equal(t, true, val)
	})

	t.Run("From MongoDB", func(t *testing.T) {
		// Type: Mongo -> SQLite Text
		got, err := strat.MapType("BSON", "mongodb", "sqlite")
		assert.NoError(t, err)
		assert.Equal(t, "TEXT", got)
		
		// Value: Mongo Map -> SQLite String
		// Fix: Use map[string]interface{} to match actual Mongo driver output
		input := map[string]interface{}{"a": 1}
		val, err := strat.ConvertValue(input, "BSON", "mongodb", "sqlite")
		assert.NoError(t, err)
		// Expect string representation
		assert.Contains(t, val.(string), "map[") 
	})
}