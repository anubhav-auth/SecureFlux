package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/convert"
	schema_pkg "github.com/anubhav-auth/synq/internal/schema"
	"github.com/anubhav-auth/synq/internal/types"
	_ "modernc.org/sqlite" // FIXED: Matches your go.mod
)

type SQLiteDestination struct {
	db *sql.DB
}

var _ adapter.DestinationAdapter = (*SQLiteDestination)(nil)

func NewSQLiteDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &SQLiteDestination{}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (d *SQLiteDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := strings.TrimPrefix(cfg.DSN, "sqlite://")

	// FIXED: Use "sqlite" driver name for modernc.org/sqlite
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("sqlite open failed: %w", err)
	}

	// OPTIMIZATION: Phase 26 Performance Tuning
	// 1. WAL Mode: Allows concurrent readers and does not block writers as aggressively.
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=WAL;"); err != nil {
		db.Close()
		return fmt.Errorf("failed to set WAL mode: %w", err)
	}

	// 2. Synchronous Normal: Faster writes by relaxing fsync requirements.
	if _, err := db.ExecContext(ctx, "PRAGMA synchronous=NORMAL;"); err != nil {
		db.Close()
		return fmt.Errorf("failed to set synchronous mode: %w", err)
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
	if schema == nil || len(schema.Fields) == 0 {
		return nil // schema-less source, skip
	}
	strategy, err := convert.Get("auto")
	if err != nil {
		return fmt.Errorf("failed to get type mapping strategy: %w", err)
	}
	ddl, err := schema_pkg.GenerateCreateTable(schema, "sqlite", strategy)
	if err != nil {
		return fmt.Errorf("failed to generate DDL for %s: %w", resource, err)
	}
	_, err = d.db.ExecContext(ctx, ddl)
	return err
}

func (d *SQLiteDestination) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	rows, err := d.db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%q)", resource))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	schema := &types.Schema{
		ResourceName: resource,
		Fields:       make(map[string]types.FieldType),
	}

	for rows.Next() {
		var cid int
		var name, dtype string
		var notnull, pk int
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &dtype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		schema.Fields[name] = types.FieldType{
			Name:         name,
			DataType:     dtype,
			IsNullable:   notnull == 0,
			IsPrimaryKey: pk > 0,
		}
	}
	return schema, nil
}

func (d *SQLiteDestination) AlterResource(ctx context.Context, resource string, schema *types.Schema) error {
	if schema == nil || len(schema.Fields) == 0 {
		return nil
	}
	strategy, err := convert.Get("auto")
	if err != nil {
		return err
	}

	var missingFields []types.FieldType
	for _, f := range schema.Fields {
		missingFields = append(missingFields, f)
	}

	statements, err := schema_pkg.GenerateAlterTable(resource, missingFields, "sqlite", strategy)
	if err != nil {
		return err
	}

	for _, stmt := range statements {
		if _, err := d.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("failed to execute alter statement: %w", err)
		}
	}
	return nil
}

// WriteBatch performs Chunked Bulk Inserts for maximum throughput
func (d *SQLiteDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. Prepare Columns (Deterministic Order)
	first := batch.Records[0].Data
	cols := make([]string, 0, len(first))
	for k := range first {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	// 2. Calculate Chunk Size
	// SQLite has a limit on variables per statement (often 32766 or 999 depending on version/build).
	// We use a safe conservative limit to split the batch into multiple INSERT statements.
	const maxParams = 30000
	numCols := len(cols)
	if numCols == 0 {
		return &adapter.WriteResult{}, nil
	}
	
	chunkSize := maxParams / numCols
	if chunkSize < 1 {
		chunkSize = 1
	}

	rowsWritten := int64(0)

	// 3. Process in Chunks
	for i := 0; i < len(batch.Records); i += chunkSize {
		end := i + chunkSize
		if end > len(batch.Records) {
			end = len(batch.Records)
		}
		chunk := batch.Records[i:end]

		// Build Placeholders: (?,?,?), (?,?,?)
		rowPlaceholder := "(" + strings.Repeat("?,", numCols-1) + "?)"
		valPlaceholders := make([]string, len(chunk))
		for j := range valPlaceholders {
			valPlaceholders[j] = rowPlaceholder
		}

		// Flatten Args
		args := make([]interface{}, 0, len(chunk)*numCols)
		for _, rec := range chunk {
			for _, col := range cols {
				args = append(args, adapter.SanitizeValue(rec.Data[col]))
			}
		}

		query := fmt.Sprintf("INSERT INTO \"%s\" (%s) VALUES %s",
			batch.Resource,
			strings.Join(cols, ", "),
			strings.Join(valPlaceholders, ", "),
		)

		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return &adapter.WriteResult{
				RowsWritten: rowsWritten,
				RowsFailed:  int64(len(batch.Records)) - rowsWritten,
				Errors:      []error{err},
			}, err
		}
		rowsWritten += int64(len(chunk))
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &adapter.WriteResult{RowsWritten: rowsWritten}, nil
}

func (d *SQLiteDestination) Commit(ctx context.Context) error { return nil }

func (d *SQLiteDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsSchemaCreation: true,
	}
}