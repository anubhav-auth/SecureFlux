package compliance

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/adapter/mysql"
	"github.com/anubhav-auth/synq/internal/types"
	_ "github.com/go-sql-driver/mysql"
)

func TestMySQLAdapter(t *testing.T) {
	// DSN for local/docker MySQL
	dsn := "root:rootpassword@tcp(localhost:3306)/dest_db?parseTime=true"
	tableName := "compliance_test"

	suite := &AdapterTestSuite{
		Name:     "MySQL",
		Resource: tableName,
		Setup: func() (adapter.SourceAdapter, adapter.DestinationAdapter, error) {
			ctx := context.Background()
			cfg := adapter.AdapterConfig{
				DSN:     dsn,
				Options: map[string]string{"allow_insecure": "true"},
			}

			// 1. Helper: Setup clean table state
			db, err := sql.Open("mysql", dsn)
			if err != nil {
				return nil, nil, fmt.Errorf("setup open failed: %w", err)
			}
			defer db.Close()

			if err := db.Ping(); err != nil {
				return nil, nil, fmt.Errorf("setup ping failed: %w", err)
			}

			_, err = db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName))
			if err != nil { return nil, nil, err }

			_, err = db.ExecContext(ctx, fmt.Sprintf(`
				CREATE TABLE %s (
					id VARCHAR(255) PRIMARY KEY,
					name VARCHAR(255),
					age INT
				)`, tableName))
			if err != nil { return nil, nil, err }

			// 2. Instantiate Adapters
			// Note: We use the factory wrapper logic or direct instantiation
			src, err := mysql.NewMySQLSourceFactory(cfg)
			if err != nil { return nil, nil, err }

			dest, err := mysql.NewMySQLDestinationFactory(cfg)
			if err != nil {
				src.Close()
				return nil, nil, err
			}

			return src, dest, nil
		},
		Teardown: func() {
			// Optional cleanup
		},
		SampleData: []types.GenericRecord{
			{
				ID: "1",
				Data: map[string]interface{}{
					"id":   "1",
					"name": "Alice",
					"age":  int32(30), // MySQL driver behavior varies, but int is standard
				},
			},
			{
				ID: "2",
				Data: map[string]interface{}{
					"id":   "2",
					"name": "Bob",
					"age":  int32(25),
				},
			},
		},
	}

	suite.Run(t)
}