package adapter

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
)

func SanitizeValue(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	v := reflect.ValueOf(val)
	kind := v.Kind()

	// 1. JSON/Map/Slice Handling
	if kind == reflect.Map || kind == reflect.Slice || kind == reflect.Array {
		if kind == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			return val // Keep []byte as binary
		}
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}

	// 2. Time Object Normalization
	if t, ok := val.(time.Time); ok {
		return t.UTC()
	}

	// 3. String -> Date Cleanup (Fixes SQLite -> MySQL)
	if str, ok := val.(string); ok {
		// Detect timestamps like "2023-12-25 14:30:00.5 +0000 UTC"
		if len(str) > 19 && str[10] == ' ' {
			// Try to parse and reformat to canonical SQL (no timezone suffix)
			if t, err := time.Parse(time.RFC3339, str); err == nil {
				return t.UTC() // Return actual object if possible
			}
			// Fallback: Strip timezone for simple string passing
			if strings.Contains(str, " +0000 UTC") {
				return strings.Replace(str, " +0000 UTC", "", 1)
			}
		}
	}

	// 4. Numeric Normalization
	switch val.(type) {
	case int32: return int(val.(int32))
	case int64: return int(val.(int64))
	}

	return val
}