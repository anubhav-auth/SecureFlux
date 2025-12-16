package postgres

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool" // CHANGED: Import pgxpool
)

type PostgresDestination struct {
	pool          *pgxpool.Pool // CHANGED: Use Pool instead of single Conn
	allowInsecure bool

	// Schema Cache: Table -> Column -> Type
	mu          sync.RWMutex
	columnTypes map[string]map[string]string
}

var _ adapter.DestinationAdapter = (*PostgresDestination)(nil)

func NewPostgresDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &PostgresDestination{
		columnTypes: make(map[string]map[string]string),
	}
	if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
		dest.allowInsecure = true
	}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (p *PostgresDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := cfg.DSN
	
	// CHANGED: Parse config for Pool (allows setting max_conns in DSN)
	pgCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("failed to parse DSN: %w", err)
	}

	if !p.allowInsecure && strings.Contains(dsn, "sslmode=disable") {
		return fmt.Errorf("insecure connection rejected")
	}

	// CHANGED: Connect using NewWithConfig to create the pool
	pool, err := pgxpool.NewWithConfig(ctx, pgCfg)
	if err != nil {
		return fmt.Errorf("postgres connect failed: %w", err)
	}
	p.pool = pool
	return nil
}

func (p *PostgresDestination) Close() error {
	if p.pool != nil {
		p.pool.Close() // CHANGED: Close the pool
	}
	return nil
}

func (p *PostgresDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	var count int
	// CHANGED: Use p.pool to acquire a connection automatically
	err := p.pool.QueryRow(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_name = $1", resource).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("table %s does not exist", resource)
	}
	return nil
}

func (p *PostgresDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

func (p *PostgresDestination) cacheSchema(ctx context.Context, table string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, ok := p.columnTypes[table]; ok {
		return nil
	}

	// CHANGED: Use p.pool
	rows, err := p.pool.Query(ctx, "SELECT column_name, data_type FROM information_schema.columns WHERE table_name = $1", table)
	if err != nil {
		return err
	}
	defer rows.Close()

	cols := make(map[string]string)
	for rows.Next() {
		var name, dtype string
		if err := rows.Scan(&name, &dtype); err == nil {
			cols[name] = dtype
		}
	}
	p.columnTypes[table] = cols
	return nil
}

// WriteBatch uses the PostgreSQL COPY protocol for maximum throughput
func (p *PostgresDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	if err := p.cacheSchema(ctx, batch.Resource); err != nil {
		return nil, fmt.Errorf("failed to cache schema: %w", err)
	}

	// CHANGED: pool.Begin() automatically acquires an idle connection from the pool
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Prepare Columns based on the first record
	first := batch.Records[0].Data
	cols := make([]string, 0, len(first))
	for k := range first {
		cols = append(cols, k)
	}

	p.mu.RLock()
	colTypes := p.columnTypes[batch.Resource]
	p.mu.RUnlock()

	// 2. Prepare Rows for CopyFrom
	rows := make([][]interface{}, 0, len(batch.Records))

	for _, rec := range batch.Records {
		vals := make([]interface{}, len(cols))
		for i, colName := range cols {
			val := adapter.SanitizeValue(rec.Data[colName])

			// SMART CASTING logic
			if targetType, ok := colTypes[colName]; ok {
				if targetType == "boolean" {
					if iVal, ok := val.(int); ok {
						val = (iVal != 0)
					} else if i64Val, ok := val.(int64); ok {
						val = (i64Val != 0)
					} else if bVal, ok := val.([]byte); ok {
						s := string(bVal)
						val = (s == "1" || s == "true")
					} else if sVal, ok := val.(string); ok {
						val = (sVal == "1" || sVal == "true")
					}
				}

				isText := (targetType == "character varying" || targetType == "text" || targetType == "json" || targetType == "jsonb")
				if isText {
					if bVal, ok := val.([]byte); ok {
						val = string(bVal)
					}
				}

				if targetType == "bytea" {
					if sVal, ok := val.(string); ok {
						val = []byte(sVal)
					}
				}
			}
			vals[i] = val
		}
		rows = append(rows, vals)
	}

	// 3. Execute Bulk Copy
	count, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{batch.Resource},
		cols,
		pgx.CopyFromRows(rows),
	)

	if err != nil {
		return &adapter.WriteResult{
			RowsFailed: int64(len(batch.Records)),
			Errors:     []error{err},
		}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &adapter.WriteResult{RowsWritten: count}, nil
}

func (p *PostgresDestination) Commit(ctx context.Context) error { return nil }

func (p *PostgresDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:       true,
		SupportsTransactions: true,
		SupportsBulkInsert:   true,
	}
}