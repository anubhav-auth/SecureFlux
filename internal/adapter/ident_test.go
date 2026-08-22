package adapter

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Tests for AUDIT.md issue #3 (SQL injection via table names).
func TestValidateIdentifier(t *testing.T) {
	valid := []string{
		"users",
		"_tmp1",
		"public.users",
		"col$1",
		"Users123",
		strings.Repeat("a", 128),
	}
	invalid := []string{
		`users"; DROP TABLE users;--`,
		"users`",
		"users' OR '1'='1",
		"with space",
		"",
		"9start",
		"a\x00b",
		"a;b",
		"a-b",
		"schema.extra.dot",
		strings.Repeat("a", 129),
	}
	for _, v := range valid {
		assert.NoError(t, ValidateIdentifier(v), "should accept %q", v)
	}
	for _, v := range invalid {
		assert.Error(t, ValidateIdentifier(v), "should reject %q", v)
	}
}

func TestValidateColumns(t *testing.T) {
	assert.NoError(t, ValidateColumns([]string{"id", "name", "created_at"}))
	err := ValidateColumns([]string{"id", `bad";--`})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "column")
}
