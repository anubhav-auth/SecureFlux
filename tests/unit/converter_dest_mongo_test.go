package unit

import (
	"testing"

	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/stretchr/testify/assert"
)

func TestDest_MongoDB(t *testing.T) {
	strat := convert.NewAutoStrategy()

	sources := []string{"postgres", "mysql", "sqlite"}

	for _, source := range sources {
		t.Run("From "+source, func(t *testing.T) {
			// Type Mapping: Anything -> BSON
			gotType, err := strat.MapType("VARCHAR", source, "mongodb")
			assert.NoError(t, err)
			assert.Equal(t, "BSON", gotType)

			// Value Conversion: Passthrough (Mongo driver handles Go types)
			input := "some_value"
			gotVal, err := strat.ConvertValue(input, "TEXT", source, "mongodb")
			assert.NoError(t, err)
			assert.Equal(t, input, gotVal)
		})
	}
}