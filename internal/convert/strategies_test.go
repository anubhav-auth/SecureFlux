package convert

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regression tests for AUDIT.md issue #15: the strict flag was previously
// accepted but ignored, making StrictStrategy identical to AutoStrategy.
func TestStrictStrategyErrorsOnUnknownDialectPair(t *testing.T) {
	s := &StrictStrategy{}
	_, err := s.MapType("TEXT", "oracle", "postgres")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "strict mode")

	_, err = s.ConvertValue("x", "TEXT", "oracle", "postgres")
	require.Error(t, err)
}

func TestStrictStrategyRejectsLossyMongoMapping(t *testing.T) {
	s := &StrictStrategy{}
	_, err := s.MapType("DOCUMENT", "mongodb", "postgres")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "schemaless BSON")
}

// AutoStrategy must remain permissive for the same inputs.
func TestAutoStrategyStaysPermissive(t *testing.T) {
	s := NewAutoStrategy()
	got, err := s.MapType("TEXT", "oracle", "postgres")
	require.NoError(t, err)
	assert.Equal(t, "TEXT", got)

	mongoGot, err := s.MapType("DOCUMENT", "mongodb", "postgres")
	require.NoError(t, err)
	assert.Equal(t, "TEXT", mongoGot)
}

// Known pairs must keep mapping identically under both strategies.
func TestStrictMatchesAutoOnKnownPairs(t *testing.T) {
	pairs := [][3]string{
		{"BIGINT", "mysql", "postgres"},
		{"INTEGER", "postgres", "mysql"},
		{"TEXT", "sqlite", "postgres"},
	}
	for _, p := range pairs {
		auto, err := NewAutoStrategy().MapType(p[0], p[1], p[2])
		require.NoError(t, err)
		strict, err := (&StrictStrategy{}).MapType(p[0], p[1], p[2])
		require.NoError(t, err)
		assert.Equal(t, auto, strict, "known pair %v must map identically", p)
	}
}
