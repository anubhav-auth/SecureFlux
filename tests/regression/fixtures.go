package regression

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

const (
	SourceDSN = "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	DestDSN   = "user:password@tcp(localhost:3306)/dest_db"
)

// Change argument to testing.TB to support both Tests and Benchmarks
func SetupV1Schema(t testing.TB) {
	ctx := context.Background()
	
	// 1. Setup Source (Postgres)
	conn, err := pgx.Connect(ctx, SourceDSN)
	require.NoError(t, err)
	defer conn.Close(ctx)

	_, err = conn.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public; GRANT ALL ON SCHEMA public TO public;")
	require.NoError(t, err)

	for i := 1; i <= 10; i++ {
		query := fmt.Sprintf(`CREATE TABLE table%d (
			id SERIAL PRIMARY KEY,
			data TEXT,
			created_at TIMESTAMP DEFAULT NOW()
		)`, i)
		if i > 1 {
			query = fmt.Sprintf(`CREATE TABLE table%d (
				id SERIAL PRIMARY KEY,
				parent_id INTEGER REFERENCES table%d(id),
				data TEXT,
				created_at TIMESTAMP DEFAULT NOW()
			)`, i, i-1)
		}
		_, err = conn.Exec(ctx, query)
		require.NoError(t, err)
	}

	// 2. Setup Destination (MySQL)
	db, err := sql.Open("mysql", DestDSN)
	require.NoError(t, err)
	defer db.Close()

	_, err = db.Exec("DROP DATABASE IF EXISTS dest_db")
	require.NoError(t, err)
	_, err = db.Exec("CREATE DATABASE dest_db")
	require.NoError(t, err)
	_, err = db.Exec("USE dest_db")
	require.NoError(t, err)
	_, err = db.Exec("SET FOREIGN_KEY_CHECKS=0")
	require.NoError(t, err)

	for i := 1; i <= 10; i++ {
		query := fmt.Sprintf(`CREATE TABLE table%d (
			id INT PRIMARY KEY AUTO_INCREMENT,
			data TEXT,
			created_at DATETIME
		)`, i)
		if i > 1 {
			query = fmt.Sprintf(`CREATE TABLE table%d (
				id INT PRIMARY KEY AUTO_INCREMENT,
				parent_id INT,
				data TEXT,
				created_at DATETIME,
				FOREIGN KEY (parent_id) REFERENCES table%d(id)
			)`, i, i-1)
		}
		_, err = db.Exec(query)
		require.NoError(t, err)
	}
	_, err = db.Exec("SET FOREIGN_KEY_CHECKS=1")
	require.NoError(t, err)
}

func PopulateV1Data(t testing.TB) {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, SourceDSN)
	require.NoError(t, err)
	defer conn.Close(ctx)

	// Clear tables first to ensure clean state for benchmarks
	for i := 10; i >= 1; i-- {
		_, err = conn.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE table%d CASCADE", i))
		if err != nil {
			// Ignore truncate errors during setup if table strictly doesn't exist yet
		}
	}

	// Insert into Table 1 (Root)
	// Increasing rows for benchmark visibility
	_, err = conn.Exec(ctx, `INSERT INTO table1 (data) SELECT 'root_' || generate_series(1, 1000)`)
	require.NoError(t, err)

	// Insert into Tables 2-10 (Children)
	for i := 2; i <= 10; i++ {
		query := fmt.Sprintf(`INSERT INTO table%d (parent_id, data) 
			SELECT id, 'child_' || id FROM table%d`, i, i-1)
		_, err = conn.Exec(ctx, query)
		require.NoError(t, err)
	}
}

func SetupPoisonData(t testing.TB) {
	ctx := context.Background()
	db, err := sql.Open("mysql", DestDSN)
	require.NoError(t, err)
	defer db.Close()
	
	// Ensure constraint exists (idempotent-ish)
	db.Exec("ALTER TABLE table1 DROP INDEX unique_data")
	_, err = db.Exec("ALTER TABLE table1 ADD CONSTRAINT unique_data UNIQUE (data(255))")
	require.NoError(t, err)

	conn, err := pgx.Connect(ctx, SourceDSN)
	require.NoError(t, err)
	defer conn.Close(ctx)
	
	_, err = conn.Exec(ctx, "INSERT INTO table1 (data) VALUES ('root_1')")
	require.NoError(t, err)
}