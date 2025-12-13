package adapter

import (
	"encoding/json"
	"time"
)

// SanitizeValue converts complex GenericRecord types into driver-compatible types.
// Specifically handles Map/Slice -> JSON String for SQL databases.
func SanitizeValue(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	switch v := val.(type) {
	case map[string]interface{}, []interface{}:
		// Convert complex structures to JSON string
		b, err := json.Marshal(v)
		if err != nil {
			return err.Error()
		}
		return string(b)
	case time.Time:
		return v.UTC()
	default:
		return v
	}
}