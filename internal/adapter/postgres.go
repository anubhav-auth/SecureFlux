package adapter

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type PostgresAdapter struct {
	conn *pgx.Conn
}

func NewPostgresAdapter() *PostgresAdapter {
	return &PostgresAdapter{}
}

func (p *PostgresAdapter) Open(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("failed to connect to postgres: %w", err)
	}
	p.conn = conn
	return nil
}

func (p *PostgresAdapter) Close(ctx context.Context) error {
	if p.conn != nil {
		return p.conn.Close(ctx)
	}
	return nil
}

func (p *PostgresAdapter) Ping(ctx context.Context) error {
	if p.conn == nil {
		return fmt.Errorf("connection not open")
	}
	return p.conn.Ping(ctx)
}

func (p *PostgresAdapter) GetTables(ctx context.Context) ([]string, error) {
	query := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		AND table_type = 'BASE TABLE';`

	rows, err := p.conn.Query(ctx, query)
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

func (p *PostgresAdapter) GetColumns(ctx context.Context, tableName string) ([]Column, error) {
	query := `
		SELECT column_name, data_type, is_nullable 
		FROM information_schema.columns 
		WHERE table_schema = 'public' 
		AND table_name = $1 
		ORDER BY ordinal_position;`

	rows, err := p.conn.Query(ctx, query, tableName)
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

func (p *PostgresAdapter) GetForeignKeys(ctx context.Context, tableName string) ([]ForeignKey, error) {
	// Query to find foreign keys by joining key_column_usage and constraint_column_usage
	query := `
		SELECT
			kcu.column_name,
			ccu.table_name AS foreign_table_name,
			ccu.column_name AS foreign_column_name
		FROM 
			information_schema.key_column_usage AS kcu
		JOIN 
			information_schema.table_constraints AS tc 
			ON kcu.constraint_name = tc.constraint_name 
			AND kcu.table_schema = tc.table_schema
		JOIN 
			information_schema.constraint_column_usage AS ccu 
			ON ccu.constraint_name = tc.constraint_name 
			AND ccu.table_schema = tc.table_schema
		WHERE 
			tc.constraint_type = 'FOREIGN KEY' 
			AND kcu.table_name = $1;`

	rows, err := p.conn.Query(ctx, query, tableName)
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

// OpenCursor implements streaming using a transaction and pgx's native streaming support.
// This satisfies FR-T01 (Server-side cursors).
func (p *PostgresAdapter) OpenCursor(ctx context.Context, tableName string) (RowIterator, error) {
	// 1. Start a transaction for the cursor
	tx, err := p.conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	// 2. Query using the transaction. 
	// pgx automatically uses a portal (server-side cursor) for Query results,
	// streaming rows instead of loading them all into memory.
	query := fmt.Sprintf("SELECT * FROM %s", tableName)
	rows, err := tx.Query(ctx, query)
	if err != nil {
		tx.Rollback(ctx)
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}

	return &PostgresIterator{rows: rows, tx: tx}, nil
}

// PostgresIterator wraps pgx.Rows to satisfy RowIterator and handle Tx cleanup.
type PostgresIterator struct {
	rows pgx.Rows
	tx   pgx.Tx
}

func (it *PostgresIterator) Next() bool {
	return it.rows.Next()
}

func (it *PostgresIterator) Scan(dest ...interface{}) error {
	return it.rows.Scan(dest...)
}

func (it *PostgresIterator) Columns() ([]string, error) {
	// pgx returns FieldDescription, we must convert to strings
	fds := it.rows.FieldDescriptions()
	names := make([]string, len(fds))
	for i, fd := range fds {
		names[i] = string(fd.Name)
	}
	return names, nil
}

func (it *PostgresIterator) Close() {
	it.rows.Close()
	// Commit the transaction (read-only) to release resources
	it.tx.Commit(context.Background())
}

func (it *PostgresIterator) Err() error {
	return it.rows.Err()
}