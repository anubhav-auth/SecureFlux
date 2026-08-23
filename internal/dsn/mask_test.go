package dsn

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Tests for AUDIT.md issue #32: the redactor must actually mask credentials.
func TestMaskURLDSN(t *testing.T) {
	assert.Equal(t,
		"postgres://REDACTED@localhost:5432/mydb",
		Mask("postgres://alice:s3cret@localhost:5432/mydb"))
	// Standard-URL mysql DSN keeps host visibility.
	assert.Equal(t,
		"mysql://REDACTED@127.0.0.1:3306/db",
		Mask("mysql://bob:hunter2@127.0.0.1:3306/db"))
	// go-sql-driver's tcp() form is not a parsable URL -> fully redacted.
	assert.Equal(t,
		"[REDACTED]",
		Mask("bob:hunter2@tcp(127.0.0.1:3306)/db"))
}

func TestMaskKeywordDSN(t *testing.T) {
	assert.Equal(t,
		"host=localhost password=REDACTED",
		Mask("host=localhost password=topsecret"))
	assert.Equal(t,
		"host=db.internal port=5432 user=REDACTED password=REDACTED",
		Mask("host=db.internal port=5432 user=admin password=ignored"))
}

func TestMaskOpaqueInput(t *testing.T) {
	assert.Equal(t, "[REDACTED]", Mask("weird-garbage-string"))
	assert.Equal(t, "", Mask(""))
}
