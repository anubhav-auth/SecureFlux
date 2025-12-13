package convert

import (
	"fmt"
	"strings"
	"time"
)

// SQL -> MongoDB
// Usually trivial as Mongo accepts most types, but specific mapping can help.
func mapStandardToMongo(t string) (string, error) {
	// Mongo is dynamic, so we usually map everything to the implicit BSON type
	return "BSON", nil
}

// MongoDB -> SQL
func mapMongoToStandard(bsonType string) (string, error) {
	// Generic hints if we had them
	return "TEXT", nil
}

// Convert: Mongo -> SQL Value
func convertMongoValue(val any, targetSystem string) (any, error) {
	if val == nil {
		return nil, nil
	}
	
	// Mongo Source Adapter already normalized ObjectID to Hex String and DateTime to time.Time
	// So we mostly deal with Go native types here.
	
	switch v := val.(type) {
	case map[string]interface{}:
		// Flatten or stringify for SQL
		// For MVP, we return string representation for JSON columns
		return fmt.Sprintf("%v", v), nil
	case []interface{}:
		return fmt.Sprintf("%v", v), nil
	case time.Time:
		return v.UTC(), nil
	}
	
	return val, nil
}