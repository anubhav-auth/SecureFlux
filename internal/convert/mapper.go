// internal/convert/mapper.go
package convert

// TypeMappingStrategy defines how types and values are converted between systems.
type TypeMappingStrategy interface {
	// Name returns the strategy identifier (e.g., "auto", "strict")
	Name() string

	// MapType returns the target database type string for a given source type.
	// sourceSystem/targetSystem: e.g., "postgres", "mysql"
	// sourceType: e.g., "VARCHAR", "JSONB"
	MapType(sourceType, sourceSystem, targetSystem string) (string, error)

	// ConvertValue transforms a raw Go value from the source into a format compatible with the destination driver.
	ConvertValue(value any, sourceType, sourceSystem, targetSystem string) (any, error)
}