// internal/schema/ddl_generator.go
package schema

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/anubhav-auth/synq/internal/types"
)

// ErrNoSchema is returned when a nil or field-less schema is passed (schema-less source).
var ErrNoSchema = errors.New("schema is nil or has no fields")

// GenerateCreateTable returns a "CREATE TABLE IF NOT EXISTS" DDL string by translating
// each field's DataType from srcSystem → destSystem using the provided TypeMappingStrategy.
// Returns ("", ErrNoSchema) if schema is nil or has no fields (schema-less source).
//
// Fields are iterated in sorted (alphabetical) order for deterministic output.
// Primary key columns get `PRIMARY KEY` appended; non-nullable columns get `NOT NULL`.
func GenerateCreateTable(s *types.Schema, destSystem string, strategy convert.TypeMappingStrategy) (string, error) {
	if s == nil || len(s.Fields) == 0 {
		return "", ErrNoSchema
	}

	// Sort field names for deterministic output
	names := make([]string, 0, len(s.Fields))
	for name := range s.Fields {
		names = append(names, name)
	}
	sort.Strings(names)

	srcSystem := s.SourceSystem
	if srcSystem == "" {
		// Fallback: pass the raw type through without translation
		srcSystem = destSystem
	}

	var cols []string
	for _, name := range names {
		field := s.Fields[name]

		// Translate type from source dialect to destination dialect
		mappedType, err := strategy.MapType(field.DataType, srcSystem, destSystem)
		if err != nil {
			// Best-effort: use the source type as-is
			mappedType = field.DataType
		}
		if mappedType == "" {
			mappedType = "TEXT"
		}

		var colDef strings.Builder
		colDef.WriteString(fmt.Sprintf("%q %s", name, mappedType))

		if !field.IsNullable {
			colDef.WriteString(" NOT NULL")
		}
		if field.IsPrimaryKey {
			colDef.WriteString(" PRIMARY KEY")
		}

		cols = append(cols, colDef.String())
	}

	ddl := fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %q (\n  %s\n)",
		s.ResourceName,
		strings.Join(cols, ",\n  "),
	)

	return ddl, nil
}
