package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/convert"
	schema_pkg "github.com/anubhav-auth/synq/internal/schema"
	"github.com/anubhav-auth/synq/internal/types"
	_ "modernc.org/sqlite" // FIXED: Matches your go.mod
)

type SQLiteDestination struct {
	db       *sql.DB
	colCache map[string][]string // Cache for sorted columns
	cacheMu  sync.RWMutex        // Mutex for colCache
}

var _ adapter.DestinationAdapter = (*SQLiteDestination)(nil)

func NewSQLiteDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &SQLiteDestination{
		colCache: make(map[string][]string),
	}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (d *SQLiteDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := strings.TrimPrefix(cfg.DSN, "sqlite://")

	// FIXED: busy_timeout and synchronous are PER-CONNECTION settings. A one-shot
	// PRAGMA on a single pooled connection does not cover the connections that
	// database/sql spawns later for concurrent writers (main + fallback workers),
	// causing instant SQLITE_BUSY errors. DSN-level pragmas are applied by the
	// driver to EVERY new connection. Skip if the caller already supplied them
	// (e.g., benchmark DSNs with explicit _pragma params).
	if !strings.Contains(dsn, "_pragma=") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)"
	}

	// FIXED: Use "sqlite" driver name for modernc.org/sqlite
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("sqlite open failed: %w", err)
	}

	// Defense-in-depth: bound the connection pool so concurrent writers stay
	// serialized enough for SQLite's single-writer model.
	db.SetMaxOpenConns(4)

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
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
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
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows for %s: %w", resource, err)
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

	// AUDIT FIX #3: table and column names are interpolated into the INSERT
	// statement; reject anything that cannot be safely quoted.
	if err := adapter.ValidateIdentifier(batch.Resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}

	// 1. Prepare Columns (Deterministic Order - Cached)
	d.cacheMu.RLock()
	cols, exists := d.colCache[batch.Resource]
	d.cacheMu.RUnlock()

	if !exists {
		firstData := batch.Records[0].Data
		cols = make([]string, 0, len(firstData))
		for k := range firstData {
			cols = append(cols, k)
		}
		sort.Strings(cols)

		if err := adapter.ValidateColumns(cols); err != nil {
			return nil, fmt.Errorf("invalid column names: %w", err)
		}

		d.cacheMu.Lock()
		d.colCache[batch.Resource] = cols
		d.cacheMu.Unlock()
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 2. Calculate Chunk Size
	const maxParams = 30000
	numCols := len(cols)
	if numCols == 0 {
		return &adapter.WriteResult{}, nil
	}
	
	chunkSize := maxParams / numCols
	if chunkSize < 1 {
		chunkSize = 1
	}

	// 3. Pre-calculate row placeholder: (?, ?, ?)
	rowPlaceholder := "(" + strings.Repeat("?,", numCols-1) + "?)"
	
	// 4. Pre-calculate query prefix
	queryPrefix := fmt.Sprintf("INSERT INTO \"%s\" (%s) VALUES ",
		batch.Resource,
		strings.Join(cols, ", "),
	)

	rowsWritten := int64(0)

	// 5. Process in Chunks
	for i := 0; i < len(batch.Records); i += chunkSize {
		end := i + chunkSize
		if end > len(batch.Records) {
			end = len(batch.Records)
		}
		chunk := batch.Records[i:end]

		var queryBuilder strings.Builder
		estSize := len(queryPrefix) + (len(chunk) * (len(rowPlaceholder) + 2))
		queryBuilder.Grow(estSize)
		queryBuilder.WriteString(queryPrefix)

		args := make([]interface{}, 0, len(chunk)*numCols)
		for k, rec := range chunk {
			if k > 0 {
				queryBuilder.WriteString(", ")
			}
			queryBuilder.WriteString(rowPlaceholder)
			for _, col := range cols {
				args = append(args, adapter.SanitizeValue(rec.Data[col]))
			}
		}

		if _, err := tx.ExecContext(ctx, queryBuilder.String(), args...); err != nil {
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