// internal/adapter/helpers.go
package adapter

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
)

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
		// Detect timestamps like "2023-12-25 14:30:00.5 +0000 UTC"
		if len(v) > 19 && v[10] == ' ' {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				return t.UTC()
			}
			if strings.Contains(v, " +0000 UTC") {
				return strings.Replace(v, " +0000 UTC", "", 1)
			}
		}
		return v
	case []byte:
		return v // Keep binary as is
	case int:
		return v
	case int64:
		return int(v) // Normalize to int for SQL drivers that prefer it
	case int32:
		return int(v)
	case int16:
		return int(v)
	case int8:
		return int(v)
	case uint:
		return int(v)
	case uint64:
		return int(v)
	case uint32:
		return int(v)
	case uint16:
		return int(v)
	case uint8:
		return int(v)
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