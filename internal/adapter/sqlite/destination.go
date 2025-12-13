package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type SQLiteDestination struct {
	db *sql.DB
}

func NewSQLiteDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &SQLiteDestination{}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (d *SQLiteDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := strings.TrimPrefix(cfg.DSN, "sqlite://")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("sqlite open failed: %w", err)
	}
	d.db = db
	return nil
}

func (d *SQLiteDestination) Close() error {
	if d.db != nil {
		return d.db.Close()
	}
	return nil
}

func (d *SQLiteDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	query := "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?"
	var count int
	if err := d.db.QueryRowContext(ctx, query, resource).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("table %s does not exist", resource)
	}
	return nil
}

func (d *SQLiteDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil 
}

func (d *SQLiteDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	first := batch.Records[0].Data
	cols := make([]string, 0, len(first))
	placeholders := make([]string, 0, len(first))
	for k := range first {
		cols = append(cols, k)
		placeholders = append(placeholders, "?")
	}

	query := fmt.Sprintf("INSERT INTO '%s' (%s) VALUES (%s)", 
		batch.Resource, 
		strings.Join(cols, ","), 
		strings.Join(placeholders, ","))

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	for _, rec := range batch.Records {
		vals := make([]interface{}, len(cols))
		for i, col := range cols {
			// Sanitize for SQL (Map -> String)
			vals[i] = adapter.SanitizeValue(rec.Data[col])
		}
		if _, err := stmt.ExecContext(ctx, vals...); err != nil {
			return &adapter.WriteResult{RowsFailed: int64(len(batch.Records)), Errors: []error{err}}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &adapter.WriteResult{RowsWritten: int64(len(batch.Records))}, nil
}

func (d *SQLiteDestination) Commit(ctx context.Context) error { return nil }

func (d *SQLiteDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:       true,
		SupportsTransactions: true,
		SupportsBulkInsert:   true,
	}
}