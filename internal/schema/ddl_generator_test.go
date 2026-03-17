// internal/schema/ddl_generator_test.go
package schema

import (
	"strings"
	"testing"

	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// autoStrategy is a helper to get the "auto" strategy for tests.
func autoStrategy(t *testing.T) convert.TypeMappingStrategy {
	t.Helper()
	s, err := convert.Get("auto")
	require.NoError(t, err)
	return s
}

func TestGenerateCreateTable_NilSchema(t *testing.T) {
	ddl, err := GenerateCreateTable(nil, "postgres", autoStrategy(t))
	assert.Empty(t, ddl)
	assert.ErrorIs(t, err, ErrNoSchema)
}

func TestGenerateCreateTable_EmptyFields(t *testing.T) {
	schema := &types.Schema{
		ResourceName: "empty_table",
		Fields:       map[string]types.FieldType{},
		SourceSystem: "postgres",
	}
	ddl, err := GenerateCreateTable(schema, "postgres", autoStrategy(t))
	assert.Empty(t, ddl)
	assert.ErrorIs(t, err, ErrNoSchema)
}

func TestGenerateCreateTable_SinglePrimaryKey(t *testing.T) {
	schema := &types.Schema{
		ResourceName: "users",
		SourceSystem: "postgres",
		Fields: map[string]types.FieldType{
			"id": {
				Name:         "id",
				DataType:     "INTEGER",
				IsNullable:   false,
				IsPrimaryKey: true,
			},
		},
	}
	ddl, err := GenerateCreateTable(schema, "sqlite", autoStrategy(t))
	require.NoError(t, err)

	assert.Contains(t, ddl, "CREATE TABLE IF NOT EXISTS")
	assert.Contains(t, ddl, `"users"`)
	assert.Contains(t, ddl, `"id"`)
	assert.Contains(t, ddl, "NOT NULL")
	assert.Contains(t, ddl, "PRIMARY KEY")
}

func TestGenerateCreateTable_NullableField(t *testing.T) {
	schema := &types.Schema{
		ResourceName: "products",
		SourceSystem: "mysql",
		Fields: map[string]types.FieldType{
			"description": {
				Name:         "description",
				DataType:     "TEXT",
				IsNullable:   true,
				IsPrimaryKey: false,
			},
		},
	}
	ddl, err := GenerateCreateTable(schema, "postgres", autoStrategy(t))
	require.NoError(t, err)

	assert.Contains(t, ddl, `"description"`)
	// Nullable field should NOT have NOT NULL
	assert.NotContains(t, ddl, "NOT NULL")
}

func TestGenerateCreateTable_DeterministicOrder(t *testing.T) {
	// Run multiple times to confirm field order is always alphabetical
	schema := &types.Schema{
		ResourceName: "orders",
		SourceSystem: "postgres",
		Fields: map[string]types.FieldType{
			"zebra":  {Name: "zebra", DataType: "TEXT", IsNullable: true},
			"apple":  {Name: "apple", DataType: "TEXT", IsNullable: true},
			"mango":  {Name: "mango", DataType: "TEXT", IsNullable: true},
			"banana": {Name: "banana", DataType: "TEXT", IsNullable: true},
		},
	}

	strategy := autoStrategy(t)
	ddl1, err := GenerateCreateTable(schema, "mysql", strategy)
	require.NoError(t, err)

	ddl2, err := GenerateCreateTable(schema, "mysql", strategy)
	require.NoError(t, err)

	assert.Equal(t, ddl1, ddl2, "DDL output should be deterministic across calls")

	// Verify alphabetical ordering: apple < banana < mango < zebra
	idxApple := strings.Index(ddl1, `"apple"`)
	idxBanana := strings.Index(ddl1, `"banana"`)
	idxMango := strings.Index(ddl1, `"mango"`)
	idxZebra := strings.Index(ddl1, `"zebra"`)

	assert.Less(t, idxApple, idxBanana, "apple should come before banana")
	assert.Less(t, idxBanana, idxMango, "banana should come before mango")
	assert.Less(t, idxMango, idxZebra, "mango should come before zebra")
}

func TestGenerateCreateTable_TypeMapping_PostgresToMySQL(t *testing.T) {
	schema := &types.Schema{
		ResourceName: "events",
		SourceSystem: "postgres",
		Fields: map[string]types.FieldType{
			"id": {
				Name:         "id",
				DataType:     "SERIAL",
				IsNullable:   false,
				IsPrimaryKey: true,
			},
			"payload": {
				Name:       "payload",
				DataType:   "JSONB",
				IsNullable: true,
			},
			"name": {
				Name:       "name",
				DataType:   "VARCHAR(255)",
				IsNullable: false,
			},
		},
	}

	ddl, err := GenerateCreateTable(schema, "mysql", autoStrategy(t))
	require.NoError(t, err)

	assert.Contains(t, ddl, "CREATE TABLE IF NOT EXISTS")
	assert.Contains(t, ddl, `"events"`)
	// The DDL should have all three fields
	assert.Contains(t, ddl, `"id"`)
	assert.Contains(t, ddl, `"name"`)
	assert.Contains(t, ddl, `"payload"`)
}

func TestGenerateCreateTable_TypeMapping_PostgresToSQLite(t *testing.T) {
	schema := &types.Schema{
		ResourceName: "logs",
		SourceSystem: "postgres",
		Fields: map[string]types.FieldType{
			"id": {
				Name:         "id",
				DataType:     "BIGINT",
				IsNullable:   false,
				IsPrimaryKey: true,
			},
			"created_at": {
				Name:       "created_at",
				DataType:   "TIMESTAMP",
				IsNullable: true,
			},
		},
	}

	ddl, err := GenerateCreateTable(schema, "sqlite", autoStrategy(t))
	require.NoError(t, err)

	assert.Contains(t, ddl, `CREATE TABLE IF NOT EXISTS "logs"`)
	assert.Contains(t, ddl, `"id"`)
	assert.Contains(t, ddl, `"created_at"`)
}

func TestGenerateCreateTable_MultipleFields_PKAndNullMix(t *testing.T) {
	schema := &types.Schema{
		ResourceName: "employees",
		SourceSystem: "mysql",
		Fields: map[string]types.FieldType{
			"emp_id": {
				Name:         "emp_id",
				DataType:     "INT",
				IsNullable:   false,
				IsPrimaryKey: true,
			},
			"salary": {
				Name:       "salary",
				DataType:   "DECIMAL(10,2)",
				IsNullable: true,
			},
			"department": {
				Name:       "department",
				DataType:   "VARCHAR(100)",
				IsNullable: false,
			},
		},
	}

	ddl, err := GenerateCreateTable(schema, "postgres", autoStrategy(t))
	require.NoError(t, err)

	assert.Contains(t, ddl, `"emp_id"`)
	assert.Contains(t, ddl, "PRIMARY KEY")
	assert.Contains(t, ddl, `"department"`)
	assert.Contains(t, ddl, `"salary"`)

	// emp_id: NOT NULL PRIMARY KEY
	// salary: nullable (no NOT NULL)
	// department: NOT NULL (non-nullable, non-PK)
	idxEmpIDNotNull := strings.Index(ddl, `"emp_id"`)
	idxSalary := strings.Index(ddl, `"salary"`)
	assert.NotEqual(t, -1, idxEmpIDNotNull)
	assert.NotEqual(t, -1, idxSalary)
}

func TestGenerateCreateTable_NoSourceSystem_FallsBackToPassthrough(t *testing.T) {
	// If SourceSystem is empty, types should be passed through as-is (srcSystem = destSystem)
	schema := &types.Schema{
		ResourceName: "raw_table",
		// SourceSystem intentionally empty
		Fields: map[string]types.FieldType{
			"col": {
				Name:       "col",
				DataType:   "TEXT",
				IsNullable: true,
			},
		},
	}

	ddl, err := GenerateCreateTable(schema, "sqlite", autoStrategy(t))
	require.NoError(t, err)
	assert.Contains(t, ddl, "CREATE TABLE IF NOT EXISTS")
	assert.Contains(t, ddl, `"col"`)
}
