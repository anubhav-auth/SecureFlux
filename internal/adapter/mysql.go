package adapter

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/anubhav-auth/synq/internal/types"
	_ "github.com/go-sql-driver/mysql"
)

type MySQLAdapter struct {
	db            *sql.DB
	allowInsecure bool
}

// Updated constructor for Fix 2 (TLS)
func NewMySQLAdapter(allowInsecure bool) *MySQLAdapter {
	return &MySQLAdapter{
		allowInsecure: allowInsecure,
	}
}

func (m *MySQLAdapter) Open(ctx context.Context, dsn string) error {
	// FIX 2: Security Enforcement
	// MySQL driver defaults to no TLS if 'tls' param is missing or false.
	if !m.allowInsecure {
		// This is a basic check. Strictly, we look for 'tls=true', 'tls=skip-verify', or a custom config name.
		// If 'tls=' is missing, or explicitly set to false, we reject.
		hasTLS := strings.Contains(dsn, "tls=")
		tlsDisabled := strings.Contains(dsn, "tls=false")

		if !hasTLS || tlsDisabled {
			return fmt.Errorf("insecure connection rejected (missing or disabled 'tls' param); use --allow-insecure to override")
		}
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("failed to open mysql connection: %w", err)
	}
	m.db = db
	return m.Ping(ctx)
}

func (m *MySQLAdapter) Close(ctx context.Context) error {
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

func (m *MySQLAdapter) Ping(ctx context.Context) error {
	if m.db == nil {
		return fmt.Errorf("connection not open")
	}
	return m.db.PingContext(ctx)
}

func (m *MySQLAdapter) GetTables(ctx context.Context) ([]string, error) {
	query := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = DATABASE() 
		AND table_type = 'BASE TABLE';`

	rows, err := m.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, err
		}
		tables = append(tables, table)
	}
	return tables, nil
}

func (m *MySQLAdapter) GetColumns(ctx context.Context, tableName string) ([]Column, error) {
	query := `
		SELECT column_name, data_type, is_nullable 
		FROM information_schema.columns 
		WHERE table_schema = DATABASE() 
		AND table_name = ? 
		ORDER BY ordinal_position;`

	rows, err := m.db.QueryContext(ctx, query, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get columns for table %s: %w", tableName, err)
	}
	defer rows.Close()

	var columns []Column
	for rows.Next() {
		var c Column
		if err := rows.Scan(&c.Name, &c.DataType, &c.IsNullable); err != nil {
			return nil, err
		}
		columns = append(columns, c)
	}
	return columns, nil
}

func (m *MySQLAdapter) GetForeignKeys(ctx context.Context, tableName string) ([]ForeignKey, error) {
	query := `
		SELECT 
			column_name, 
			referenced_table_name, 
			referenced_column_name 
		FROM 
			information_schema.key_column_usage 
		WHERE 
			table_schema = DATABASE() 
			AND table_name = ? 
			AND referenced_table_name IS NOT NULL;`

	rows, err := m.db.QueryContext(ctx, query, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get foreign keys for table %s: %w", tableName, err)
	}
	defer rows.Close()

	var fks []ForeignKey
	for rows.Next() {
		var fk ForeignKey
		if err := rows.Scan(&fk.ColumnName, &fk.RefTableName, &fk.RefColumnName); err != nil {
			return nil, err
		}
		fks = append(fks, fk)
	}
	return fks, nil
}

func (m *MySQLAdapter) OpenCursor(ctx context.Context, tableName string) (RowIterator, error) {
	query := fmt.Sprintf("SELECT * FROM %s", tableName)
	rows, err := m.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query table %s: %w", tableName, err)
	}

	return &MySQLIterator{rows: rows}, nil
}

type MySQLIterator struct {
	rows *sql.Rows
}

func (it *MySQLIterator) Next() bool {
	return it.rows.Next()
}

func (it *MySQLIterator) Scan(dest ...interface{}) error {
	return it.rows.Scan(dest...)
}

func (it *MySQLIterator) Columns() ([]string, error) {
	return it.rows.Columns()
}

func (it *MySQLIterator) Close() {
	it.rows.Close()
}

func (it *MySQLIterator) Err() error {
	return it.rows.Err()
}

func (m *MySQLAdapter) InsertBatch(ctx context.Context, batch *types.Batch) error {
	if len(batch.Rows) == 0 {
		return nil
	}

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	firstRow := batch.Rows[0]
	cols := make([]string, 0, len(firstRow))
	for k := range firstRow {
		cols = append(cols, k)
	}

	var queryBuilder strings.Builder
	queryBuilder.WriteString(fmt.Sprintf("INSERT INTO %s (", batch.TableName))
	
	for i, col := range cols {
		if i > 0 {
			queryBuilder.WriteString(", ")
		}
		queryBuilder.WriteString(fmt.Sprintf("`%s`", col)) 
	}
	queryBuilder.WriteString(") VALUES ")

	args := make([]interface{}, 0, len(batch.Rows)*len(cols))
	
	for rIdx, row := range batch.Rows {
		if rIdx > 0 {
			queryBuilder.WriteString(", ")
		}
		queryBuilder.WriteString("(")
		for cIdx, col := range cols {
			if cIdx > 0 {
				queryBuilder.WriteString(", ")
			}
			queryBuilder.WriteString("?")
			args = append(args, row[col])
		}
		queryBuilder.WriteString(")")
	}

	_, err = tx.ExecContext(ctx, queryBuilder.String(), args...)
	if err != nil {
		return fmt.Errorf("batch insert failed: %w", err)
	}

	return tx.Commit()
}

// FIX 3: Implementation of GetRowCount for ETA calculation
func (m *MySQLAdapter) GetRowCount(ctx context.Context, tableName string) (int64, error) {
    query := fmt.Sprintf("SELECT COUNT(*) FROM `%s`", tableName)
    
    var count int64
    err := m.db.QueryRowContext(ctx, query).Scan(&count)
    if err != nil {
        return 0, fmt.Errorf("failed to get row count for table %s: %w", tableName, err)
    }
    return count, nil
}