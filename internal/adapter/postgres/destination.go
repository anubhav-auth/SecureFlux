package postgres

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/jackc/pgx/v5"
)

type PostgresDestination struct {
	conn          *pgx.Conn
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
	pgCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("failed to parse DSN: %w", err)
	}

	if !p.allowInsecure && strings.Contains(dsn, "sslmode=disable") {
		return fmt.Errorf("insecure connection rejected")
	}

	conn, err := pgx.ConnectConfig(ctx, pgCfg)
	if err != nil {
		return fmt.Errorf("postgres connect failed: %w", err)
	}
	p.conn = conn
	return nil
}

func (p *PostgresDestination) Close() error {
	if p.conn != nil {
		return p.conn.Close(context.Background())
	}
	return nil
}

func (p *PostgresDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	var count int
	err := p.conn.QueryRow(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_name = $1", resource).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("table %s does not exist", resource)
	}
	return nil
}

func (p *PostgresDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error { return nil }

func (p *PostgresDestination) cacheSchema(ctx context.Context, table string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	
	if _, ok := p.columnTypes[table]; ok {
		return nil
	}

	rows, err := p.conn.Query(ctx, "SELECT column_name, data_type FROM information_schema.columns WHERE table_name = $1", table)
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

func (p *PostgresDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 { return &adapter.WriteResult{}, nil }

	if err := p.cacheSchema(ctx, batch.Resource); err != nil {
		return nil, fmt.Errorf("failed to cache schema: %w", err)
	}

	tx, err := p.conn.Begin(ctx)
	if err != nil { return nil, err }
	defer tx.Rollback(ctx)

	first := batch.Records[0].Data
	cols := make([]string, 0, len(first))
	for k := range first { cols = append(cols, k) }

	placeholders := make([]string, len(cols))
	for i := range placeholders { placeholders[i] = fmt.Sprintf("$%d", i+1) }

	query := fmt.Sprintf("INSERT INTO \"%s\" (\"%s\") VALUES (%s)", 
		batch.Resource, 
		strings.Join(cols, "\", \""), 
		strings.Join(placeholders, ", "),
	)

	p.mu.RLock()
	colTypes := p.columnTypes[batch.Resource]
	p.mu.RUnlock()

	for _, rec := range batch.Records {
		vals := make([]interface{}, len(cols))
		for i, colName := range cols {
			val := adapter.SanitizeValue(rec.Data[colName])
			
			// SMART CASTING to resolve Driver Impedance Mismatches
			if targetType, ok := colTypes[colName]; ok {
				
				// 1. Boolean Casting (MySQL 1/0 -> Bool)
				if targetType == "boolean" {
					if iVal, ok := val.(int); ok {
						val = (iVal != 0)
					} else if i64Val, ok := val.(int64); ok {
						val = (i64Val != 0)
					} else if bVal, ok := val.([]byte); ok {
						// MySQL returns "1" as []byte for TINYINT(1) sometimes
						s := string(bVal)
						val = (s == "1" || s == "true")
					} else if sVal, ok := val.(string); ok {
						val = (sVal == "1" || sVal == "true")
					}
				}

				// 2. Text Casting (MySQL/SQLite []byte -> VARCHAR/JSON/TEXT)
				// Ensures pgx sends these as Text params, assuming valid UTF8
				isText := (targetType == "character varying" || targetType == "text" || targetType == "json" || targetType == "jsonb")
				if isText {
					if bVal, ok := val.([]byte); ok {
						val = string(bVal)
					}
				}

				// 3. Binary Casting (SQLite String -> BYTEA)
				if targetType == "bytea" {
					if sVal, ok := val.(string); ok {
						val = []byte(sVal)
					}
				}
			}
			vals[i] = val
		}

		if _, err := tx.Exec(ctx, query, vals...); err != nil {
			return &adapter.WriteResult{RowsFailed: int64(len(batch.Records)), Errors: []error{err}}, err
		}
	}

	if err := tx.Commit(ctx); err != nil { return nil, err }
	return &adapter.WriteResult{RowsWritten: int64(len(batch.Records))}, nil
}

func (p *PostgresDestination) Commit(ctx context.Context) error { return nil }

func (p *PostgresDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema: true, SupportsTransactions: true, SupportsBulkInsert: true,
	}
}