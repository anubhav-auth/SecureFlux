package adapter

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

// SanitizeValue converts complex GenericRecord types into driver-compatible types.
// It uses reflection to handle any Map or Slice (e.g. bson.M, primitive.A) by converting them to JSON strings.
func SanitizeValue(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	v := reflect.ValueOf(val)
	kind := v.Kind()

	// Handle Maps and Slices -> JSON String
	if kind == reflect.Map || kind == reflect.Slice || kind == reflect.Array {
		// Exception: Keep []byte as is (binary data)
		if kind == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			return val
		}

		// Marshall complex structures to JSON string
		b, err := json.Marshal(val)
		if err != nil {
			// Fallback to string representation if JSON fails
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}

	// Handle Time (UTC Normalization)
	if t, ok := val.(time.Time); ok {
		return t.UTC()
	}

	// Normalize numeric types (int32/int64 -> int) for strict drivers like pgx
	switch val.(type) {
	case int32:
		return int(val.(int32))
	case int64:
		return int(val.(int64))
	}

	return val
}