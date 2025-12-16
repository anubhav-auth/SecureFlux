package unit

import (
	"fmt"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/stretchr/testify/assert"
)

func TestDest_SQL(t *testing.T) {
	strat := convert.NewAutoStrategy()

	// 1. From PostgreSQL Source
	t.Run("From Postgres", func(t *testing.T) {
		// To MySQL
		got, err := strat.MapType("INTEGER", "postgres", "mysql")
		assert.NoError(t, err)
		assert.Equal(t, "INT", got)
		
		// To Postgres (Identity usually, or cross-version mapping)
		// Assuming identity for same-system in this context unless mapper differs
	})

	// 2. From MySQL Source
	t.Run("From MySQL", func(t *testing.T) {
		// To Postgres
		got, err := strat.MapType("TINYINT(1)", "mysql", "postgres")
		assert.NoError(t, err)
		assert.Equal(t, "BOOLEAN", got)

		// Value: MySQL TinyInt 1 -> Postgres Boolean true
		val, err := strat.ConvertValue(int64(1), "TINYINT(1)", "mysql", "postgres")
		assert.NoError(t, err)
		assert.Equal(t, true, val)
	})

	// 3. From SQLite Source
	t.Run("From SQLite", func(t *testing.T) {
		// To Postgres
		gotPg, err := strat.MapType("INTEGER", "sqlite", "postgres")
		assert.NoError(t, err)
		assert.Equal(t, "BIGINT", gotPg)

		// To MySQL
		gotMy, err := strat.MapType("INTEGER", "sqlite", "mysql")
		assert.NoError(t, err)
		assert.Equal(t, "BIGINT", gotMy)
		
		// Value: SQLite Time String -> Postgres/MySQL UTC Time
		now := time.Now()
		val, err := strat.ConvertValue(now, "DATETIME", "sqlite", "postgres")
		assert.NoError(t, err)
		assert.Equal(t, now.UTC(), val)
	})

	// 4. From MongoDB Source
	t.Run("From MongoDB", func(t *testing.T) {
		// Type: Mongo ObjectId -> SQL Text
		gotType, err := strat.MapType("ObjectId", "mongodb", "postgres")
		assert.NoError(t, err)
		assert.Equal(t, "TEXT", gotType)

		// Value: Mongo Map -> SQL JSON String
		mongoMap := map[string]interface{}{"a": 1}
		val, err := strat.ConvertValue(mongoMap, "BSON", "mongodb", "mysql")
		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("%v", mongoMap), val)
	})
}