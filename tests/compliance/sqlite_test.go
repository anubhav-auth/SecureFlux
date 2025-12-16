package compliance

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/adapter/sqlite"
	"github.com/anubhav-auth/synq/internal/types"
	_ "modernc.org/sqlite"
)

func TestSQLiteAdapter(t *testing.T) {
	// Use a temp file for the test database
	tempFile, _ := os.CreateTemp("", "compliance_*.db")
	tempFile.Close()
	dbPath := tempFile.Name()
	
	// Clean up file after test
	defer os.Remove(dbPath)

	dsn := fmt.Sprintf("sqlite://%s", dbPath)
	tableName := "compliance_test"

	suite := &AdapterTestSuite{
		Name:     "SQLite",
		Resource: tableName,
		Setup: func() (adapter.SourceAdapter, adapter.DestinationAdapter, error) {
			ctx := context.Background()
			cfg := adapter.AdapterConfig{DSN: dsn}

			// 1. Setup Table
			// We must open the actual file without the 'sqlite://' prefix for standard sql.Open if reusing driver logic,
			// or just let the factory handle the connection and we use a separate connection for setup.
			setupDSN := dbPath // modernc.org/sqlite uses path directly
			
			db, err := sql.Open("sqlite", setupDSN)
			if err != nil { return nil, nil, err }
			defer db.Close()

			_, err = db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName))
			if err != nil { return nil, nil, err }

			_, err = db.ExecContext(ctx, fmt.Sprintf(`
				CREATE TABLE %s (
					id TEXT PRIMARY KEY,
					name TEXT,
					age INTEGER
				)`, tableName))
			if err != nil { return nil, nil, err }

			// 2. Create Adapters
			src, err := sqlite.NewSQLiteSourceFactory(cfg)
			if err != nil { return nil, nil, err }

			dest, err := sqlite.NewSQLiteDestinationFactory(cfg)
			if err != nil {
				src.Close()
				return nil, nil, err
			}

			return src, dest, nil
		},
		Teardown: func() {
			// Adapter Close() is called by the suite logic or we can ensure it here
		},
		SampleData: []types.GenericRecord{
			{
				ID: "1",
				Data: map[string]interface{}{
					"id":   "1",
					"name": "Alice",
					"age":  int64(30), // SQLite returns int64
				},
			},
			{
				ID: "2",
				Data: map[string]interface{}{
					"id":   "2",
					"name": "Bob",
					"age":  int64(25),
				},
			},
		},
	}

	suite.Run(t)
}