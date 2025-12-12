// internal/convert/strategies.go
package convert

import (
	"fmt"
)

// --- Auto Strategy (Default) ---
type AutoStrategy struct{}

func (s *AutoStrategy) Name() string { return "auto" }

func (s *AutoStrategy) MapType(sourceType, sourceSys, targetSys string) (string, error) {
	// Delegate to specific system pair converters
	return mapTypeSystems(sourceType, sourceSys, targetSys, false)
}

func (s *AutoStrategy) ConvertValue(val any, sourceType, sourceSys, targetSys string) (any, error) {
	return convertValueSystems(val, sourceType, sourceSys, targetSys, false)
}

// --- Strict Strategy ---
type StrictStrategy struct{}

func (s *StrictStrategy) Name() string { return "strict" }

func (s *StrictStrategy) MapType(sourceType, sourceSys, targetSys string) (string, error) {
	return mapTypeSystems(sourceType, sourceSys, targetSys, true)
}

func (s *StrictStrategy) ConvertValue(val any, sourceType, sourceSys, targetSys string) (any, error) {
	return convertValueSystems(val, sourceType, sourceSys, targetSys, true)
}

// --- Permissive Strategy ---
type PermissiveStrategy struct{}

func (s *PermissiveStrategy) Name() string { return "permissive" }

func (s *PermissiveStrategy) MapType(sourceType, sourceSys, targetSys string) (string, error) {
	t, err := mapTypeSystems(sourceType, sourceSys, targetSys, false)
	if err != nil {
		// Fallback to generic text type
		return "TEXT", nil
	}
	return t, nil
}

func (s *PermissiveStrategy) ConvertValue(val any, sourceType, sourceSys, targetSys string) (any, error) {
	v, err := convertValueSystems(val, sourceType, sourceSys, targetSys, false)
	if err != nil {
		// Fallback to string representation
		return fmt.Sprintf("%v", val), nil
	}
	return v, nil
}

// --- Central Dispatcher for System Pairs ---

func mapTypeSystems(sType, sSys, tSys string, strict bool) (string, error) {
	key := sSys + "->" + tSys
	
	switch key {
	case "postgres->mysql":
		return mapPostgresToMySQL(sType)
	case "mysql->postgres":
		return mapMySQLToPostgres(sType)
	default:
		// Identity or unknown: assume types match or rely on driver defaults
		return sType, nil
	}
}

func convertValueSystems(val any, sType, sSys, tSys string, strict bool) (any, error) {
	key := sSys + "->" + tSys
	
	switch key {
	case "postgres->mysql":
		return convertPostgresToMySQL(val, sType)
	case "mysql->postgres":
		return convertMySQLToPostgres(val, sType)
	default:
		return val, nil
	}
}