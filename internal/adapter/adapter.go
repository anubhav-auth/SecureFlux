package adapter

import (
	"context"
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

type DBAdapter interface {
	// Connection Management
	Open(ctx context.Context, dsn string) error
	Close(ctx context.Context) error
	Ping(ctx context.Context) error

	GetTables(ctx context.Context) ([]string, error)
	GetColumns(ctx context.Context, tableName string) ([]Column, error)
	GetForeignKeys(ctx context.Context, tableName string) ([]ForeignKey, error)
}