package adapter

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// Tests for AUDIT.md issues #23 (int truncation) and #25 (timestamp heuristic).

func TestSanitizeValueIntWidths(t *testing.T) {
	assert.Equal(t, int64(42), SanitizeValue(int64(42)))
	assert.Equal(t, int64(math.MaxInt32)+1, SanitizeValue(int64(math.MaxInt32)+1), "int64 above int32 must survive")
	big := uint64(math.MaxInt64) + 1
	assert.Equal(t, "9223372036854775808", SanitizeValue(big), "uint64 overflow must become exact decimal string, not wrap negative")
}

func TestSanitizeValueTimestampParsing(t *testing.T) {
	want := time.Date(2023, 12, 25, 14, 30, 0, 500000000, time.UTC)
	got := SanitizeValue("2023-12-25 14:30:00.5 +0000 UTC") // Go time.String() form
	parsed, ok := got.(time.Time)
	assert.True(t, ok, "Go timestamp string should parse to time.Time, got %T", got)
	if ok {
		assert.True(t, want.Equal(parsed))
	}

	plain := SanitizeValue("2023-12-25 14:30:00")
	pt, ok2 := plain.(time.Time)
	assert.True(t, ok2, "plain datetime should parse, got %T", plain)
	if ok2 {
		assert.True(t, time.Date(2023, 12, 25, 14, 30, 0, 0, time.UTC).Equal(pt))
	}
}

func TestSanitizeValueDoesNotMangleNonTimestamps(t *testing.T) {
	for _, s := range []string{
		"Hello World!!! and more text",
		"user went to the market today", // space at index 10
		"short str",
	} {
		assert.IsType(t, "", SanitizeValue(s), "%q must pass through untouched", s)
	}
}

func TestSanitizeValueTimeTimeNormalizesUTC(t *testing.T) {
	loc := time.FixedZone("X", 3600)
	in := time.Date(2024, 1, 1, 12, 0, 0, 0, loc)
	out := SanitizeValue(in).(time.Time)
	assert.True(t, out.Location() == time.UTC)
}
