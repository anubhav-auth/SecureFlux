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
// internal/schema/ddl_generator.go

func GenerateCreateTable(s *types.Schema, destSystem string, strategy convert.TypeMappingStrategy) (string, error) {
	if s == nil || len(s.Fields) == 0 {
		return "", ErrNoSchema
	}

	// 1. Sort field names for deterministic output
	names := make([]string, 0, len(s.Fields))
	for name := range s.Fields {
		names = append(names, name)
	}
	sort.Strings(names)

	srcSystem := s.SourceSystem
	if srcSystem == "" {
		srcSystem = destSystem
	}

	var cols []string
	var pkCols []string // ADD THIS: To track composite primary keys

	for _, name := range names {
		field := s.Fields[name]

		mappedType, err := strategy.MapType(field.DataType, srcSystem, destSystem)
		if err != nil {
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

        // NEW: Add UNIQUE constraint inline
        if field.IsUnique && !field.IsPrimaryKey {
            colDef.WriteString(" UNIQUE")
        }

        if field.IsPrimaryKey {
            pkCols = append(pkCols, fmt.Sprintf("%q", name))
        }

        cols = append(cols, colDef.String())
    }

	// ADD THIS BLOCK:
	// If there are primary keys, add them as a single table-level constraint.
	// This supports both single keys and composite keys (like in product_tags).
	// If there are primary keys, add them as a single table-level constraint.
    if len(pkCols) > 0 {
        cols = append(cols, fmt.Sprintf("PRIMARY KEY (%s)", strings.Join(pkCols, ", ")))
    }

    // NEW: Add table-level FOREIGN KEY constraints
    for _, fk := range s.ForeignKeys {
        cols = append(cols, fmt.Sprintf("FOREIGN KEY (%q) REFERENCES %q(%q)", fk.FromColumn, fk.To, fk.ToColumn))
    }

    ddl := fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %q (\n  %s\n)",
		s.ResourceName,
		strings.Join(cols, ",\n  "),
	)

	return ddl, nil
}

// GenerateAlterTable returns a list of ALTER TABLE statements to add missing columns.
func GenerateAlterTable(resource string, missingFields []types.FieldType, destSystem string, strategy convert.TypeMappingStrategy) ([]string, error) {
	var statements []string

	for _, field := range missingFields {
		mappedType, err := strategy.MapType(field.DataType, "", destSystem)
		if err != nil {
			mappedType = field.DataType
		}
		if mappedType == "" {
			mappedType = "TEXT"
		}

		var colDef strings.Builder
		colDef.WriteString(fmt.Sprintf("%q %s", field.Name, mappedType))

		if !field.IsNullable {
			colDef.WriteString(" NOT NULL")
		}
		
		if field.IsUnique {
			colDef.WriteString(" UNIQUE")
		}

		stmt := fmt.Sprintf("ALTER TABLE %q ADD COLUMN %s", resource, colDef.String())
		statements = append(statements, stmt)
	}

	return statements, nil
}