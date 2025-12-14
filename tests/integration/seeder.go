package integration

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

var ddlDialects = map[string]map[string]string{
	"postgres": {
		"BLOB": "BYTEA", "DATETIME": "TIMESTAMP", "JSON": "JSONB", "TINYINT": "BOOLEAN",
	},
	"mysql": {
		"BLOB": "LONGBLOB", "DATETIME": "DATETIME(6)", "JSON": "JSON", "TINYINT": "TINYINT(1)",
	},
	"sqlite": {
		"BLOB": "BLOB", "DATETIME": "TEXT", "JSON": "TEXT", "TINYINT": "INTEGER",
	},
}

type Seeder struct {
	DSN    string
	Scheme string
}

func NewSeeder(dsn string) *Seeder {
	scheme := strings.Split(dsn, "://")[0]
	return &Seeder{DSN: dsn, Scheme: scheme}
}

// SetupDB prepares the database.
// insertData: If false, only creates tables (for Destination).
func (s *Seeder) SetupDB(t *testing.T, insertData bool) {
	ctx := context.Background()

	// 1. Connect
	driver := s.Scheme
	dsnToUse := s.DSN
	if s.Scheme == "postgres" {
		driver = "pgx"
	} else {
		dsnToUse = strings.Replace(s.DSN, s.Scheme+"://", "", 1)
	}

	if s.Scheme == "sqlite" {
		dir := filepath.Dir(dsnToUse)
		_ = os.MkdirAll(dir, 0755)
	}
	
	db, err := sql.Open(driver, dsnToUse)
	if err != nil {
		t.Fatalf("Failed to open SQL connection: %v", err)
	}
	defer db.Close()

	// 2. Drop Old Tables
	tables := []string{"all_types", "users"}
	for _, tbl := range tables {
		stmt := fmt.Sprintf("DROP TABLE IF EXISTS %s", tbl)
		if s.Scheme == "postgres" {
			stmt += " CASCADE"
		}
		db.ExecContext(ctx, stmt)
	}

	// 3. Create Schema
	ddl := s.buildDDL()
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	// 4. Insert Data (Source Only)
	if insertData {
		s.insertRecords(t, ctx, db)
	}
}

func (s *Seeder) buildDDL() string {
	mapping := ddlDialects[s.Scheme]
	getType := func(std string) string {
		if val, ok := mapping[std]; ok { return val }
		return std
	}

	return fmt.Sprintf(`
		CREATE TABLE all_types (
			id INT PRIMARY KEY,
			col_varchar VARCHAR(255),
			col_text TEXT,
			col_int INT,
			col_bigint BIGINT,
			col_float DECIMAL(20,5),
			col_bool %s,
			col_date DATE,
			col_datetime %s,
			col_blob %s,
			col_json %s
		);`, 
		getType("TINYINT"), 
		getType("DATETIME"),
		getType("BLOB"),
		getType("JSON"),
	)
}

func (s *Seeder) insertRecords(t *testing.T, ctx context.Context, db *sql.DB) {
	query := `INSERT INTO all_types (id, col_varchar, col_text, col_int, col_bigint, col_float, col_bool, col_date, col_datetime, col_blob, col_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	
	if s.Scheme == "postgres" {
		query = sqlRebind(query)
	}

	// Row 1: Max/Complex
	_, err := db.ExecContext(ctx, query,
		1, "Special: ✨🔥🚀", strings.Repeat("A", 1000), math.MaxInt32, int64(math.MaxInt64), 12345.67891,
		true, // Driver handles Bool mapping
		time.Date(2023, 12, 25, 0, 0, 0, 0, time.UTC),
		time.Date(2023, 12, 25, 14, 30, 0, 500000000, time.UTC),
		[]byte{0xDE, 0xAD, 0xBE, 0xEF},
		`{"key": "value", "nested": [1, 2]}`,
	)
	if err != nil {
		t.Fatalf("Failed to insert row 1: %v", err)
	}

	// Row 2: Empty/Min
	_, err = db.ExecContext(ctx, query,
		2, "", "", math.MinInt32, int64(math.MinInt64), -999.99999,
		false,
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC),
		[]byte{},
		`{}`,
	)
	if err != nil {
		t.Fatalf("Failed to insert row 2: %v", err)
	}
}

func sqlRebind(query string) string {
	parts := strings.Split(query, "?")
	var sb strings.Builder
	for i, p := range parts {
		sb.WriteString(p)
		if i < len(parts)-1 {
			sb.WriteString(fmt.Sprintf("$%d", i+1))
		}
	}
	return sb.String()
}