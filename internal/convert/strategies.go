package convert

import (
	"fmt"
	"strings"
	"sync"
)

// AutoStrategy applies overrides if present, otherwise attempts best-effort mapping.
type AutoStrategy struct{
	mu        sync.RWMutex
	overrides map[string]string 
}

func NewAutoStrategy() *AutoStrategy {
	return &AutoStrategy{
		overrides: make(map[string]string),
	}
}

func (s *AutoStrategy) Name() string { return "auto" }

func (s *AutoStrategy) SetOverride(sourceSys, targetSys, sourceType, targetType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%s|%s|%s", sourceSys, targetSys, strings.ToUpper(sourceType))
	s.overrides[key] = targetType
}

func (s *AutoStrategy) MapType(st, ss, ts string) (string, error) { 
	s.mu.RLock()
	key := fmt.Sprintf("%s|%s|%s", ss, ts, strings.ToUpper(st))
	target, found := s.overrides[key]
	s.mu.RUnlock()

	if found {
		return target, nil
	}
	return mapTypeSystems(st, ss, ts, false) 
}

func (s *AutoStrategy) ConvertValue(v any, st, ss, ts string) (any, error) { 
	return convertValueSystems(v, st, ss, ts, false) 
}

// StrictStrategy fails on ambiguous conversions.
type StrictStrategy struct{}
func (s *StrictStrategy) Name() string { return "strict" }
func (s *StrictStrategy) MapType(st, ss, ts string) (string, error) { return mapTypeSystems(st, ss, ts, true) }
func (s *StrictStrategy) ConvertValue(v any, st, ss, ts string) (any, error) { return convertValueSystems(v, st, ss, ts, true) }

// PermissiveStrategy falls back to TEXT/String on failure.
type PermissiveStrategy struct{}
func (s *PermissiveStrategy) Name() string { return "permissive" }
func (s *PermissiveStrategy) MapType(st, ss, ts string) (string, error) {
	t, err := mapTypeSystems(st, ss, ts, false)
	if err != nil { return "TEXT", nil }
	return t, nil
}
func (s *PermissiveStrategy) ConvertValue(v any, st, ss, ts string) (any, error) {
	val, err := convertValueSystems(v, st, ss, ts, false)
	if err != nil { return fmt.Sprintf("%v", v), nil }
	return val, nil
}

// Helpers

// AUDIT FIX #15: the strict flag is now honored. In strict mode, unknown
// dialect pairs error instead of silently passing the type/value through,
// and lossy hardcoded mappings (mongo -> SQL) are rejected.
func mapTypeSystems(sType, sSys, tSys string, strict bool) (string, error) {
	key := sSys + "->" + tSys
	switch key {
	case "postgres->mysql": return mapPostgresToMySQL(sType)
	case "mysql->postgres": return mapMySQLToPostgres(sType)
	case "sqlite->postgres": return mapSQLiteToPostgres(sType)
	case "sqlite->mysql": return mapSQLiteToMySQL(sType)
	case "postgres->sqlite", "mysql->sqlite": return mapStandardToSQLite(sType)
	// Mongo Mappings
	case "mongodb->postgres", "mongodb->mysql", "mongodb->sqlite":
		if strict {
			return "", fmt.Errorf("strict mode: %s stores schemaless BSON; no exact %s equivalent for %q", sSys, tSys, sType)
		}
		return "TEXT", nil
	case "postgres->mongodb", "mysql->mongodb", "sqlite->mongodb": return "BSON", nil
	case "sqlite->sqlite", "mongodb->mongodb": return sType, nil // Identity
	default:
		if strict {
			return "", fmt.Errorf("strict mode: no type mapping defined for dialect pair %s", key)
		}
		return sType, nil
	}
}

func convertValueSystems(val any, sType, sSys, tSys string, strict bool) (any, error) {
	key := sSys + "->" + tSys
	switch key {
	case "postgres->mysql": return convertPostgresToMySQL(val, sType)
	case "mysql->postgres": return convertMySQLToPostgres(val, sType)
	case "sqlite->postgres", "sqlite->mysql": return convertSQLiteValue(val, tSys)
	case "postgres->sqlite", "mysql->sqlite": return val, nil
	// Mongo Conversions
	case "mongodb->postgres", "mongodb->mysql", "mongodb->sqlite": return convertMongoValue(val, tSys)
	case "postgres->mongodb", "mysql->mongodb", "sqlite->mongodb": return val, nil // Mongo accepts anything
	default:
		if strict {
			return nil, fmt.Errorf("strict mode: no value conversion defined for dialect pair %s", key)
		}
		return val, nil
	}
}