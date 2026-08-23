// internal/adapter/mongodb/dsn.go
package mongodb

import "strings"

// AUDIT FIX (dedup): database-name extraction from the DSN was duplicated
// in source.go and destination.go. ExtractDatabaseName is the single
// implementation: config option wins; else parse from URI path, stripping
// query params; fallback "test".
func ExtractDatabaseName(dsn string, opts map[string]string) string {
	if val, ok := opts["database"]; ok && val != "" {
		return val
	}
	trimmed := strings.TrimPrefix(dsn, "mongodb://")
	if strings.HasPrefix(dsn, "mongodb+srv://") {
		trimmed = strings.TrimPrefix(dsn, "mongodb+srv://")
	}
	slashIdx := strings.LastIndex(trimmed, "/")
	if slashIdx == -1 {
		return "test"
	}
	dbPart := trimmed[slashIdx+1:]
	if qIdx := strings.Index(dbPart, "?"); qIdx != -1 {
		dbPart = dbPart[:qIdx]
	}
	if dbPart == "" {
		return "test"
	}
	return dbPart
}
