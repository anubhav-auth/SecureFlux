package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/convert"
	schema_pkg "github.com/anubhav-auth/synq/internal/schema"
	"github.com/anubhav-auth/synq/internal/types"
	_ "github.com/go-sql-driver/mysql"
)

type MySQLDestination struct {
	db            *sql.DB
	allowInsecure bool
}

var _ adapter.DestinationAdapter = (*MySQLDestination)(nil)

func NewMySQLDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &MySQLDestination{}
	if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
		dest.allowInsecure = true
	}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (m *MySQLDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := cfg.DSN

	if !m.allowInsecure {
		hasTLS := strings.Contains(dsn, "tls=")
		tlsDisabled := strings.Contains(dsn, "tls=false")
		if !hasTLS || tlsDisabled {
			return fmt.Errorf("insecure connection rejected; use --allow-insecure to override")
		}
	}

	if strings.HasPrefix(dsn, "mysql://") {
		dsn = strings.TrimPrefix(dsn, "mysql://")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("mysql open failed: %w", err)
	}

	// OPTIMIZATION: Configure Connection Pool
	maxConns := 25
	if val, ok := cfg.Options["max_conns"]; ok {
		if v, err := strconv.Atoi(val); err == nil && v > 0 {
			maxConns = v
		}
	}
	
	maxIdle := 5
	if val, ok := cfg.Options["max_idle_conns"]; ok {
		if v, err := strconv.Atoi(val); err == nil && v > 0 {
			maxIdle = v
		}
	}

	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxIdle)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("mysql ping failed: %w", err)
	}

	m.db = db
	return nil
}

func (m *MySQLDestination) Close() error {
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

func (m *MySQLDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	query := `
		SELECT COUNT(*) 
		FROM information_schema.tables 
		WHERE table_schema = DATABASE() 
		AND table_name = ?`

	var count int
	err := m.db.QueryRowContext(ctx, query, resource).Scan(&count)
	if err != nil {
		return fmt.Errorf("failed to validate resource %s: %w", resource, err)
	}
	if count == 0 {
		return fmt.Errorf("destination table '%s' does not exist", resource)
	}
	return nil
}

func (m *MySQLDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	if schema == nil || len(schema.Fields) == 0 {
		return nil // schema-less source, skip
	}
	strategy, err := convert.Get("auto")
	if err != nil {
		return fmt.Errorf("failed to get type mapping strategy: %w", err)
	}
	ddl, err := schema_pkg.GenerateCreateTable(schema, "mysql", strategy)
	if err != nil {
		return fmt.Errorf("failed to generate DDL for %s: %w", resource, err)
	}
	_, err = m.db.ExecContext(ctx, ddl)
	return err
}

// WriteBatch performs Chunked Bulk Inserts
func (m *MySQLDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// 1. Prepare Columns (Deterministic Order)
	firstData := batch.Records[0].Data
	cols := make([]string, 0, len(firstData))
	for k := range firstData {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	// 2. Chunking Logic (Limit params per query to avoid max_allowed_packet issues)
	// MySQL supports many params, but packet size is the limit. 
	// We conservatively chunk at ~2000 rows or ~30000 params to be safe.
	const maxParams = 30000
	numCols := len(cols)
	if numCols == 0 {
		return &adapter.WriteResult{RowsWritten: int64(len(batch.Records))}, nil // No-op for empty cols
	}
	chunkSize := maxParams / numCols
	if chunkSize < 1 { chunkSize = 1 }
	if chunkSize > 2000 { chunkSize = 2000 } // Cap at 2000 rows per insert for diminishing returns

	rowsWritten := int64(0)

	for i := 0; i < len(batch.Records); i += chunkSize {
		end := i + chunkSize
		if end > len(batch.Records) {
			end = len(batch.Records)
		}
		chunk := batch.Records[i:end]

		placeholders := make([]string, len(cols))
		for j := range placeholders {
			placeholders[j] = "?"
		}
		rowPlaceholder := "(" + strings.Join(placeholders, ", ") + ")"

		var queryBuilder strings.Builder
		// Pre-allocate builder size
		estSize := 50 + (len(chunk) * (len(rowPlaceholder) + 2))
		queryBuilder.Grow(estSize)

		queryBuilder.WriteString("INSERT INTO `")
		queryBuilder.WriteString(batch.Resource)
		queryBuilder.WriteString("` (")
		for k, col := range cols {
			if k > 0 {
				queryBuilder.WriteString(", ")
			}
			queryBuilder.WriteString("`" + col + "`")
		}
		queryBuilder.WriteString(") VALUES ")

		args := make([]interface{}, 0, len(chunk)*len(cols))

		for k, record := range chunk {
			if k > 0 {
				queryBuilder.WriteString(", ")
			}
			queryBuilder.WriteString(rowPlaceholder)

			for _, col := range cols {
				val := adapter.SanitizeValue(record.Data[col])
				args = append(args, val)
			}
		}

		_, err = tx.ExecContext(ctx, queryBuilder.String(), args...)
		if err != nil {
			return &adapter.WriteResult{
				RowsWritten: rowsWritten,
				RowsFailed:  int64(len(batch.Records)) - rowsWritten,
				Errors:      []error{err},
			}, err
		}
		rowsWritten += int64(len(chunk))
	}

	if err := tx.Commit(); err != nil {
		return &adapter.WriteResult{
			RowsWritten: rowsWritten,
			RowsFailed:  0,
			Errors:      []error{err},
		}, fmt.Errorf("commit failed: %w", err)
	}

	return &adapter.WriteResult{
		RowsWritten: rowsWritten,
		RowsFailed:  0,
	}, nil
}

func (m *MySQLDestination) Commit(ctx context.Context) error {
	return nil
}

func (m *MySQLDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsUpsert:         false,
		SupportsSchemaCreation: true,
		SupportsIdempotent:     false,
	}
}