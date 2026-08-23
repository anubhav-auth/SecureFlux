// internal/adapter/helpers.go
package adapter

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"time"
)

// AUDIT FIX #25: explicit layouts, newest-first. The old heuristic
// (v[10]==' ' + RFC3339 attempt) could never match its own example format
// and blindly stripped " +0000 UTC" suffixes from arbitrary strings.
var timestampLayouts = []string{
	"2006-01-02 15:04:05.999999999 -0700 MST", // Go time.String() output
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	time.RFC3339Nano,
	time.RFC3339,
}

// looksLikeTimestamp gates parsing to strings shaped like a date, so
// arbitrary text containing a space at index 10 is never mangled.
func looksLikeTimestamp(v string) bool {
	return len(v) >= 19 && v[4] == '-' && v[7] == '-' && v[10] == ' '
}

// SanitizeValue normalizes data for destination drivers.
// OPTIMIZATION: Uses type switch first to avoid expensive reflection for common types.
func SanitizeValue(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	// Fast path: Type Switch (Zero reflection overhead for scalar types)
	switch v := val.(type) {
	case string:
		// Date Cleanup (Fixes SQLite -> MySQL)
		if looksLikeTimestamp(v) {
			for _, layout := range timestampLayouts {
				if t, err := time.Parse(layout, v); err == nil {
					return t.UTC()
				}
			}
		}
		return v
	case []byte:
		return v // Keep binary as is
	case int:
		return int64(v)
	case int64:
		// AUDIT FIX #23: pass through — narrowing to platform-dependent int
		// silently truncated on 32-bit builds; database/sql accepts int64.
		return v
	case int32:
		return int64(v)
	case int16:
		return int64(v)
	case int8:
		return int64(v)
	case uint:
		return uint64ToI64(uint64(v))
	case uint64:
		return uint64ToI64(v)
	case uint32:
		return int64(v)
	case uint16:
		return int64(v)
	case uint8:
		return int64(v)
	case float64:
		return v
	case float32:
		return float64(v)
	case bool:
		return v
	case time.Time:
		return v.UTC()
	}

	// Slow path: Reflection for complex types (Maps, Slices, Structs)
	rv := reflect.ValueOf(val)
	kind := rv.Kind()

	if kind == reflect.Map || kind == reflect.Slice || kind == reflect.Array {
		// Optimization check: Byte slice might get caught here if typed differently (e.g. types.JSON)
		if kind == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
			return val // Keep []byte as binary
		}

		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}

	return val
}

func uint64ToI64(v uint64) interface{} {
	if v > math.MaxInt64 {
		// Values above int64 range cannot be represented exactly; keep the
		// decimal string so no silent wraparound occurs downstream.
		return fmt.Sprintf("%d", v)
	}
	return int64(v)
}
