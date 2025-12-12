// tests/integration_mysql_mysql_test.go
package tests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	
	// Register Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMySQLToMySQLMigration(t *testing.T) {
	// 1. Setup DB Connections (Admin)
	// Connecting without DB selected to create others
	adminDSN := "root:rootpassword@tcp(localhost:3306)/"
	adminDB, err := sql.Open("mysql", adminDSN)
	require.NoError(t, err)
	defer adminDB.Close()

	// 2. Create Source and Dest Schemas
	_, err = adminDB.Exec("DROP DATABASE IF EXISTS source_mysql")
	require.NoError(t, err)
	_, err = adminDB.Exec("CREATE DATABASE source_mysql")
	require.NoError(t, err)
	
	// FIX: Grant permissions to 'user' for the new database
	_, err = adminDB.Exec("GRANT ALL PRIVILEGES ON source_mysql.* TO 'user'@'%'")
	require.NoError(t, err)
	
	_, err = adminDB.Exec("DROP DATABASE IF EXISTS dest_mysql")
	require.NoError(t, err)
	_, err = adminDB.Exec("CREATE DATABASE dest_mysql")
	require.NoError(t, err)

	// FIX: Grant permissions to 'user' for the destination database
	_, err = adminDB.Exec("GRANT ALL PRIVILEGES ON dest_mysql.* TO 'user'@'%'")
	require.NoError(t, err)

	// 3. Populate Source (source_mysql)
	srcDSN := "user:password@tcp(localhost:3306)/source_mysql?parseTime=true"
	srcDB, err := sql.Open("mysql", srcDSN)
	require.NoError(t, err)
	defer srcDB.Close()

	_, err = srcDB.Exec(`
		CREATE TABLE products (
			id INT PRIMARY KEY AUTO_INCREMENT,
			name VARCHAR(255),
			price DECIMAL(10,2),
			active TINYINT(1)
		)
	`)
	require.NoError(t, err)

	_, err = srcDB.Exec("INSERT INTO products (name, price, active) VALUES ('Widget A', 10.50, 1), ('Widget B', 20.00, 0)")
	require.NoError(t, err)

	// 4. Prepare Destination (dest_mysql)
	destDSN := "user:password@tcp(localhost:3306)/dest_mysql?parseTime=true"
	destDB, err := sql.Open("mysql", destDSN)
	require.NoError(t, err)
	defer destDB.Close()

	_, err = destDB.Exec(`
		CREATE TABLE products (
			id INT PRIMARY KEY AUTO_INCREMENT,
			name VARCHAR(255),
			price DECIMAL(10,2),
			active TINYINT(1)
		)
	`)
	require.NoError(t, err)

	// 5. Run Migration
	cfg := &config.Config{
		SourceDSN:      "mysql://" + srcDSN,
		DestDSN:        "mysql://" + destDSN,
		BatchSize:      10,
		Workers:        1,
		AllowInsecure:  true,
		OutputPath:     "mysql_mysql_report.json",
		DLQPath:        "mysql_mysql_failures.jsonl",
		Tables:         config.TableFilter{Include: []string{"products"}},
	}

	err = orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// 6. Verify
	var count int
	err = destDB.QueryRow("SELECT COUNT(*) FROM products").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	var name string
	err = destDB.QueryRow("SELECT name FROM products WHERE id=1").Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "Widget A", name)
}