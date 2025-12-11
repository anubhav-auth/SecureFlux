package adapter

import (
	"context"
	"github.com/anubhav-auth/synq/internal/types"
)

// Column represents metadata for a single database column
type Column struct {
	Name       string
	DataType   string
	IsNullable string // "YES" or "NO"
}

// ForeignKey represents a dependency between tables
type ForeignKey struct {
	ColumnName    string
	RefTableName  string
	RefColumnName string
}

// RowIterator abstracts sql.Rows and pgx.Rows for streaming
type RowIterator interface {
	Next() bool
	Scan(dest ...interface{}) error
	Columns() ([]string, error)
	Close()
	Err() error
}

type DBAdapter interface {
	// Connection Management
	Open(ctx context.Context, dsn string) error
	Close(ctx context.Context) error
	Ping(ctx context.Context) error

	// Schema Introspection
	GetTables(ctx context.Context) ([]string, error)
	GetColumns(ctx context.Context, tableName string) ([]Column, error)
	GetForeignKeys(ctx context.Context, tableName string) ([]ForeignKey, error)
	
	// Data Streaming & Stats
	OpenCursor(ctx context.Context, tableName string) (RowIterator, error)
	GetRowCount(ctx context.Context, tableName string) (int64, error) // Added for Fix 3

	// Data Loading
	InsertBatch(ctx context.Context, batch *types.Batch) error
}