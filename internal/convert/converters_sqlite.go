package convert

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// --- SQLite -> SQL (Postgres/MySQL) ---

func mapSQLiteToStandard(sqliteType string) string {
	sqliteType = strings.ToUpper(sqliteType)
	
	// SQLite allows loose type definitions (e.g. "VARCHAR(255)"), 
	// but strictly has 5 storage classes. We map hints if present.
	if strings.Contains(sqliteType, "INT") {
		return "INTEGER"
	}
	if strings.Contains(sqliteType, "CHAR") || strings.Contains(sqliteType, "TEXT") || strings.Contains(sqliteType, "CLOB") {
		return "TEXT"
	}
	if strings.Contains(sqliteType, "BLOB") {
		return "BLOB" // Maps to BYTEA/LONGBLOB
	}
	if strings.Contains(sqliteType, "REAL") || strings.Contains(sqliteType, "FLOA") || strings.Contains(sqliteType, "DOUB") {
		return "DECIMAL"
	}
	if strings.Contains(sqliteType, "BOOL") {
		return "BOOLEAN"
	}
	if strings.Contains(sqliteType, "TIME") || strings.Contains(sqliteType, "DATE") {
		return "TIMESTAMP"
	}
	
	return "TEXT" // Default fallback
}

func mapSQLiteToPostgres(t string) (string, error) {
	std := mapSQLiteToStandard(t)
	switch std {
	case "INTEGER": return "BIGINT", nil // SQLite ints can be 64-bit
	case "BLOB": return "BYTEA", nil
	case "DECIMAL": return "NUMERIC", nil
	default: return std, nil
	}
}

func mapSQLiteToMySQL(t string) (string, error) {
	std := mapSQLiteToStandard(t)
	switch std {
	case "INTEGER": return "BIGINT", nil
	case "TEXT": return "LONGTEXT", nil
	case "BLOB": return "LONGBLOB", nil
	case "BOOLEAN": return "TINYINT(1)", nil
	case "TIMESTAMP": return "DATETIME", nil
	default: return std, nil
	}
}

// --- SQL -> SQLite ---

func mapStandardToSQLite(t string) (string, error) {
	t = strings.ToUpper(t)
	if strings.Contains(t, "INT") {
		return "INTEGER", nil
	}
	if strings.Contains(t, "CHAR") || strings.Contains(t, "TEXT") || strings.Contains(t, "JSON") {
		return "TEXT", nil
	}
	if strings.Contains(t, "BLOB") || strings.Contains(t, "BYTE") {
		return "BLOB", nil
	}
	if strings.Contains(t, "REAL") || strings.Contains(t, "FLOAT") || strings.Contains(t, "DOUB") || strings.Contains(t, "NUMERIC") || strings.Contains(t, "DECIMAL") {
		return "REAL", nil
	}
	if strings.Contains(t, "BOOL") {
		return "INTEGER", nil // SQLite uses 0/1
	}
	return "TEXT", nil
}

// --- Value Conversion ---

func convertSQLiteValue(val any, targetSystem string) (any, error) {
	if val == nil {
		return nil, nil
	}

	// SQLite driver (modernc) often returns:
	// int64, float64, []byte, string, nil
	
	switch v := val.(type) {
	case time.Time:
		return v.UTC(), nil
	case string:
		// Attempt to parse time strings if target expects generic time (naive check)
		// For MVP we assume string pass-through is safe unless we add strict schema awareness
		return v, nil
	}
	return val, nil
}