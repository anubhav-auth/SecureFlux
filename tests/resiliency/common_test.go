package resiliency

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	// Drivers
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	// Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func getTestEnvironments(t *testing.T) map[string]string {
	_ = os.MkdirAll("./test_data", 0755)

	return map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db",
		"mongodb":  "mongodb://user:password@localhost:27017/test_db?authSource=admin",
		"sqlite":   "sqlite://./test_data/resiliency.db",
	}
}

func connectSQL(t *testing.T, dbType, dsn string) *sql.DB {
	driver := "mysql"
	cleanDSN := strings.Replace(dsn, "mysql://", "", 1)

	if dbType == "postgres" {
		driver = "pgx"
		cleanDSN = dsn
		// Add connection timeout for postgres
		if !strings.Contains(cleanDSN, "connect_timeout") {
			sep := "?"
			if strings.Contains(cleanDSN, "?") {
				sep = "&"
			}
			cleanDSN += sep + "connect_timeout=5"
		}
	} else if dbType == "sqlite" {
		driver = "sqlite"
		cleanDSN = strings.TrimPrefix(dsn, "sqlite://")
	}

	// Force strict mode for MySQL to ensure data truncation throws errors
	if dbType == "mysql" && !strings.Contains(cleanDSN, "sql_mode") {
		sep := "?"
		if strings.Contains(cleanDSN, "?") {
			sep = "&"
		}
		cleanDSN += sep + "sql_mode=STRICT_ALL_TABLES"
	}

	db, err := sql.Open(driver, cleanDSN)
	require.NoError(t, err, "Failed to open SQL connection")

	// Set connection pool limits
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Second * 10)

	// Verify connection (Fail fast if container is paused/down)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = db.PingContext(ctx)
	require.NoError(t, err, "Failed to ping %s database at %s", dbType, cleanDSN)

	return db
}

func verifyRowCount(t *testing.T, dbType, dsn, table string, expected int) {
	ctx := context.Background()

	if dbType == "mongodb" {
		client, err := mongo.Connect(ctx, options.Client().ApplyURI(dsn))
		require.NoError(t, err)
		defer client.Disconnect(ctx)

		count, err := client.Database("test_db").Collection(table).CountDocuments(ctx, bson.D{})
		require.NoError(t, err)
		assert.Equal(t, int64(expected), count, "MongoDB row count mismatch")
		return
	}

	db := connectSQL(t, dbType, dsn)
	defer db.Close()

	var count int
	err := db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, expected, count, "SQL row count mismatch")
}

func verifyDLQCount(t *testing.T, path string, expected int) {
	content, err := os.ReadFile(path)
	if expected == 0 {
		if os.IsNotExist(err) {
			return
		}
		assert.Empty(t, content, "Expected empty DLQ but found content")
		return
	}
	require.NoError(t, err, "Failed to read DLQ file")

	lines := 0
	s := string(content)
	if len(s) > 0 {
		lines = strings.Count(s, "\n")
		if !strings.HasSuffix(s, "\n") {
			lines++
		}
	}
	assert.Equal(t, expected, lines, "DLQ line count mismatch")
}
