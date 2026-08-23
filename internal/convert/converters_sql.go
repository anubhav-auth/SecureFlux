// internal/convert/converters_sql.go
package convert

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// lenRe extracts a length suffix like "(255)" from a type name, tolerating
// internal whitespace such as "VARCHAR ( 1024 )".
var lenRe = regexp.MustCompile(`\(\s*(\d+)\s*\)`)

// extractLength returns the declared length of a type such as
// "VARCHAR(120)" or "CHARACTER VARYING(64)", or -1 if absent.
func extractLength(t string) int {
	m := lenRe.FindStringSubmatch(strings.ToUpper(t))
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return -1
	}
	return n
}

// --- PostgreSQL -> MySQL ---

func mapPostgresToMySQL(pgType string) (string, error) {
	pgType = strings.ToUpper(pgType)
	
	// Handle arrays (simple detection)
	if strings.HasSuffix(pgType, "[]") || strings.HasPrefix(pgType, "_") {
		return "LONGTEXT", nil // Flatten arrays to JSON string
	}

	// AUDIT FIX #21: preserve declared VARCHAR lengths. This must run before
	// the exact-match switch, which cannot catch parameterized names like
	// VARCHAR(120). Bare VARCHAR widens to TEXT rather than truncating.
	if strings.HasPrefix(pgType, "VARCHAR") || strings.HasPrefix(pgType, "CHARACTER VARYING") {
		if n := extractLength(pgType); n > 0 {
			return fmt.Sprintf("VARCHAR(%d)", n), nil
		}
		return "TEXT", nil
	}

	switch pgType {
	case "INTEGER", "INT4", "INT":
		return "INT", nil
	case "BIGINT", "INT8":
		return "BIGINT", nil
	case "SMALLINT", "INT2":
		return "SMALLINT", nil
	case "SERIAL", "BIGSERIAL":
		return "BIGINT", nil // Auto-increment handled by dest definition usually
	case "TEXT":
		return "LONGTEXT", nil
	case "BOOLEAN", "BOOL":
		return "TINYINT(1)", nil
	case "TIMESTAMP", "TIMESTAMPTZ", "TIMESTAMP WITH TIME ZONE":
		return "DATETIME(6)", nil
	case "NUMERIC", "DECIMAL":
		return "DECIMAL(65,30)", nil
	case "JSON", "JSONB":
		return "LONGTEXT", nil // Or JSON if MySQL 5.7+
	case "UUID":
		return "CHAR(36)", nil
	case "BYTEA":
		return "LONGBLOB", nil
	default:
		return "TEXT", nil // Safe default for unknown types
	}
}

func convertPostgresToMySQL(val any, pgType string) (any, error) {
	if val == nil {
		return nil, nil
	}

	// 1. Time Handling
	// Postgres driver might return time.Time, MySQL driver expects time.Time or string
	if t, ok := val.(time.Time); ok {
		// Ensure UTC for consistency
		return t.UTC(), nil
	}

	// 2. Boolean Handling
	// Postgres returns bool, MySQL expects 0/1 (TinyInt) usually handled by driver, 
	// but explicit conversion ensures safety.
	if b, ok := val.(bool); ok {
		if b {
			return 1, nil
		}
		return 0, nil
	}

	// 3. Map/Slice (JSON/Array) -> String
	switch v := val.(type) {
	case map[string]interface{}, []interface{}:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal complex type: %w", err)
		}
		return string(b), nil
	}

	return val, nil
}

// --- MySQL -> PostgreSQL ---

func mapMySQLToPostgres(mysqlType string) (string, error) {
	mysqlType = strings.ToUpper(mysqlType)

	// AUDIT FIX #2: width-specific checks MUST run before the generic "INT"
	// substring check, because "BIGINT"/"TINYINT"/"SMALLINT" all contain "INT".
	// Unsigned widths are widened to the next larger signed type.
	switch {
	case strings.Contains(mysqlType, "BIGINT UNSIGNED"):
		// uint64 does not fit in a signed BIGINT; NUMERIC(20,0) holds it exactly.
		return "NUMERIC(20,0)", nil
	case strings.Contains(mysqlType, "BIGINT"):
		return "BIGINT", nil
	case strings.Contains(mysqlType, "INT UNSIGNED"):
		// uint32 does not fit in a signed INTEGER.
		return "BIGINT", nil
	case strings.Contains(mysqlType, "TINYINT(1)"):
		return "BOOLEAN", nil
	case strings.Contains(mysqlType, "SMALLINT"):
		return "SMALLINT", nil
	case strings.Contains(mysqlType, "MEDIUMINT"), strings.Contains(mysqlType, "INT"):
		return "INTEGER", nil
	}
	if strings.Contains(mysqlType, "FLOAT") || strings.Contains(mysqlType, "DOUBLE") || strings.Contains(mysqlType, "REAL") {
		return "DOUBLE PRECISION", nil
	}
	if strings.Contains(mysqlType, "CHAR") || strings.Contains(mysqlType, "TEXT") {
		return "TEXT", nil
	}
    // NEW: Handle DATE types explicitly
	if strings.Contains(mysqlType, "DATE") && !strings.Contains(mysqlType, "TIME") {
		return "DATE", nil
	}
	if strings.Contains(mysqlType, "DATETIME") || strings.Contains(mysqlType, "TIMESTAMP") {
		return "TIMESTAMP", nil
	}
	if strings.Contains(mysqlType, "DECIMAL") || strings.Contains(mysqlType, "NUMERIC") {
		return "NUMERIC", nil
	}
	if strings.Contains(mysqlType, "JSON") {
		return "JSONB", nil
	}
	if strings.Contains(mysqlType, "BLOB") {
		return "BYTEA", nil
	}

	return "TEXT", nil
}

func convertMySQLToPostgres(val any, mysqlType string) (any, error) {
	if val == nil {
		return nil, nil
	}

	// 1. Boolean Handling (MySQL TinyInt 1/0 -> Postgres Bool)
	// Usually comes as int64 or []byte depending on driver config
	if i, ok := val.(int64); ok {
		if strings.Contains(strings.ToUpper(mysqlType), "TINYINT(1)") {
			return i == 1, nil
		}
	}
    // Handle []byte from MySQL text/blobs
    if b, ok := val.([]byte); ok {
        // If target is JSONB, validate?
        // For now, return string as pgx handles string->text/jsonb well
        return string(b), nil
    }

	return val, nil
}