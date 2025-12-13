// tests/integration_test.go
package tests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	
	// Register Adapters for Integration Tests
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib" 
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Database Configuration
const (
	SourceDSN = "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	DestDSN   = "user:password@tcp(localhost:3306)/dest_db"
)

func TestEndToEndMigration(t *testing.T) {
	// 1. Setup Database State
	resetDatabases(t)

	// 2. Define Configuration for the Run
	cfg := &config.Config{
		SourceDSN:      SourceDSN,
		DestDSN:        "mysql://" + DestDSN, // Add scheme for Orchestrator/Registry
		BatchSize:      100,
		Workers:        1,
		ErrorThreshold: 0.1, 
		DLQPath:        "test_failures.jsonl",
		OutputPath:     "test_report.json",
		Mappings:       nil, 
        AllowInsecure:  true, 
	}

	// 3. Run the Migration
	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err, "Migration should complete without fatal error")

	// 4. Verification
	verifyDestinationData(t)
}

func resetDatabases(t *testing.T) {
	// --- Setup Source (Postgres) ---
	srcDB, err := sql.Open("pgx", SourceDSN)
	require.NoError(t, err)
	defer srcDB.Close()

	// Reset Schema
	_, err = srcDB.Exec(`
		DROP SCHEMA public CASCADE;
		CREATE SCHEMA public;
		GRANT ALL ON SCHEMA public TO "user";
		GRANT ALL ON SCHEMA public TO public;
		
		CREATE TABLE users (
			id SERIAL PRIMARY KEY,
			email VARCHAR(255) NOT NULL,
			active BOOLEAN
		);
		CREATE TABLE orders (
			id SERIAL PRIMARY KEY,
			user_id INTEGER REFERENCES users(id),
			total NUMERIC(10,2)
		);
	`)
	require.NoError(t, err)

	// Seed Data
	_, err = srcDB.Exec(`INSERT INTO users (email, active) SELECT 'user' || generate_series(1, 100) || '@test.com', true`)
	require.NoError(t, err)
	
	// Insert duplicate to trigger failure
	_, err = srcDB.Exec(`INSERT INTO users (email, active) VALUES ('duplicate@test.com', true), ('duplicate@test.com', true)`)
	require.NoError(t, err)

	// 50 Orders linked to valid users
	_, err = srcDB.Exec(`INSERT INTO orders (user_id, total) SELECT generate_series(1, 50), 99.99`)
	require.NoError(t, err)

	// --- Setup Destination (MySQL) ---
	destDB, err := sql.Open("mysql", DestDSN)
	require.NoError(t, err)
	defer destDB.Close()

	// Reset Schema
	_, err = destDB.Exec(`DROP DATABASE IF EXISTS dest_db`)
	require.NoError(t, err)
	_, err = destDB.Exec(`CREATE DATABASE dest_db`)
	require.NoError(t, err)
	_, err = destDB.Exec(`USE dest_db`)
	require.NoError(t, err)

	// MySQL Schema with Constraints
	_, err = destDB.Exec(`
		CREATE TABLE users (
			id INT PRIMARY KEY,
			email VARCHAR(255),
			active TINYINT(1),
			UNIQUE(email)
		);
	`)
	require.NoError(t, err)

	_, err = destDB.Exec(`
		CREATE TABLE orders (
			id INT PRIMARY KEY,
			user_id INT,
			total DECIMAL(10,2),
			FOREIGN KEY (user_id) REFERENCES users(id)
		);
	`)
	require.NoError(t, err)
}

func verifyDestinationData(t *testing.T) {
	destDB, err := sql.Open("mysql", DestDSN)
	require.NoError(t, err)
	defer destDB.Close()

	// 1. Verify Users Count (100 unique + 1 successful duplicate = 101)
	var userCount int
	err = destDB.QueryRow("SELECT COUNT(*) FROM dest_db.users").Scan(&userCount)
	require.NoError(t, err)
	assert.Equal(t, 101, userCount, "Should have 101 users")

	// 2. Verify Orders Count
	var orderCount int
	err = destDB.QueryRow("SELECT COUNT(*) FROM dest_db.orders").Scan(&orderCount)
	require.NoError(t, err)
	assert.Equal(t, 50, orderCount, "Should have 50 orders")
	
	// 3. Verify Data Integrity
	var email string
	err = destDB.QueryRow("SELECT email FROM dest_db.users WHERE id = 1").Scan(&email)
	require.NoError(t, err)
	assert.Equal(t, "user1@test.com", email)
}