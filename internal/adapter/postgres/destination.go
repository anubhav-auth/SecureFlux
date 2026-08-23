package postgres

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/anubhav-auth/synq/internal/adapter"
	schema_pkg "github.com/anubhav-auth/synq/internal/schema"
	"github.com/anubhav-auth/synq/internal/convert"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresDestination struct {
	pool          *pgxpool.Pool
	allowInsecure bool
	mu            sync.RWMutex
	columnTypes   map[string]map[string]string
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
	pgCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("failed to parse DSN: %w", err)
	}

	if !p.allowInsecure && strings.Contains(dsn, "sslmode=disable") {
		return fmt.Errorf("insecure connection rejected")
	}

	// FIX #10: Configure pool sizing to prevent connection exhaustion.
	// Without this, the pool uses pgxpool defaults which may not align with
	// the write semaphore (writeLimit up to workers*3, min 20).
	pgCfg.MaxConns = 20
	pgCfg.MinConns = 2

	pool, err := pgxpool.NewWithConfig(ctx, pgCfg)
	if err != nil {
		return fmt.Errorf("postgres connect failed: %w", err)
	}
	p.pool = pool
	return nil
}

func (p *PostgresDestination) Close() error {
	if p.pool != nil {
		p.pool.Close()
	}
	return nil
}

func (p *PostgresDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	var count int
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
	if schema == nil || len(schema.Fields) == 0 {
		return nil // schema-less source, skip
	}
	strategy, err := convert.Get("auto")
	if err != nil {
		return fmt.Errorf("failed to get type mapping strategy: %w", err)
	}
	ddl, err := schema_pkg.GenerateCreateTable(schema, "postgres", strategy)
	if err != nil {
		return fmt.Errorf("failed to generate DDL for %s: %w", resource, err)
	}
	_, err = p.pool.Exec(ctx, ddl)
	return err
}

func (p *PostgresDestination) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	rows, err := p.pool.Query(ctx, `
        SELECT column_name, data_type, is_nullable 
        FROM information_schema.columns 
        WHERE table_schema = 'public' AND table_name = $1`, resource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	schema := &types.Schema{
		ResourceName: resource,
		Fields:       make(map[string]types.FieldType),
	}

	for rows.Next() {
		var name, dtype, isNullable string
		if err := rows.Scan(&name, &dtype, &isNullable); err != nil {
			return nil, err
		}
		schema.Fields[name] = types.FieldType{
			Name:       name,
			DataType:   dtype,
			IsNullable: isNullable == "YES",
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows for %s: %w", resource, err)
	}
	return schema, nil
}

func (p *PostgresDestination) AlterResource(ctx context.Context, resource string, schema *types.Schema) error {
	if schema == nil || len(schema.Fields) == 0 {
		return nil
	}

	if err := adapter.ValidateIdentifier(resource); err != nil {
		return fmt.Errorf("invalid resource name: %w", err)
	}
	strategy, err := convert.Get("auto")
	if err != nil {
		return err
	}

	// AUDIT FIX #17: actually diff against the existing table. The old code
	// copied ALL fields into "missingFields" and generated ALTERs for columns
	// that already existed.
	if err := p.cacheSchema(ctx, resource); err != nil {
		return fmt.Errorf("failed to load existing schema for diff: %w", err)
	}
	p.mu.RLock()
	existing := p.columnTypes[resource]
	p.mu.RUnlock()

	var missingFields []types.FieldType
	for _, f := range schema.Fields {
		if _, found := existing[strings.ToLower(f.Name)]; !found {
			missingFields = append(missingFields, f)
		}
	}
	if len(missingFields) == 0 {
		return nil // nothing to add
	}

	statements, err := schema_pkg.GenerateAlterTable(resource, missingFields, "postgres", strategy)
	if err != nil {
		return err
	}

	for _, stmt := range statements {
		if _, err := p.pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("failed to execute alter statement: %w", err)
		}
	}
	
	// Clear cache to force reload on next WriteBatch
	p.mu.Lock()
	delete(p.columnTypes, resource)
	p.mu.Unlock()
	
	return nil
}

// AUDIT FIX #16: the write lock is no longer held across DB I/O. A full
// Lock() around pool.Query + iteration blocked every concurrent WriteBatch
// for ALL tables. Now: RLock fast path, introspection unlocked, then a
// short Lock to store (first writer wins).
func (p *PostgresDestination) cacheSchema(ctx context.Context, table string) error {
	p.mu.RLock()
	_, cached := p.columnTypes[table]
	p.mu.RUnlock()
	if cached {
		return nil
	}

	rows, err := p.pool.Query(ctx, "SELECT column_name, data_type FROM information_schema.columns WHERE table_name = $1", table)
	if err != nil {
		return fmt.Errorf("schema introspection for %s: %w", table, err)
	}
	defer rows.Close()

	cols := make(map[string]string)
	for rows.Next() {
		var name, dtype string
		if err := rows.Scan(&name, &dtype); err != nil {
			return fmt.Errorf("scanning schema row for %s: %w", table, err)
		}
		cols[name] = dtype
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterating rows for %s: %w", table, err)
	}

	p.mu.Lock()
	if _, exists := p.columnTypes[table]; !exists {
		p.columnTypes[table] = cols
	}
	p.mu.Unlock()
	return nil
}

// WriteBatch uses the PostgreSQL COPY protocol with Zero-Allocation Streaming
func (p *PostgresDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	if err := p.cacheSchema(ctx, batch.Resource); err != nil {
		return nil, fmt.Errorf("failed to cache schema: %w", err)
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Prepare Columns
	first := batch.Records[0].Data
	cols := make([]string, 0, len(first))
	for k := range first {
		cols = append(cols, k)
	}

	p.mu.RLock()
	colTypes := p.columnTypes[batch.Resource]
	p.mu.RUnlock()

	// 2. Create Zero-Alloc Source Iterator
	// OPTIMIZATION: Instead of allocating [][]interface{} for CopyFromRows,
	// we use a custom iterator that streams rows on demand.
	source := &batchSource{
		records:  batch.Records,
		cols:     cols,
		colTypes: colTypes,
		idx:      -1,
		values:   make([]interface{}, len(cols)), // Pre-allocated reusable buffer
	}

	// 3. Execute Copy
	count, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{batch.Resource},
		cols,
		source, // Streaming interface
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

// batchSource implements pgx.CopyFromSource for zero-allocation streaming
type batchSource struct {
	records  []types.GenericRecord
	cols     []string
	colTypes map[string]string
	idx      int
	values   []interface{}
	err      error
}

func (s *batchSource) Next() bool {
	s.idx++
	return s.idx < len(s.records)
}

func (s *batchSource) Values() ([]interface{}, error) {
	rec := s.records[s.idx]

	// Reuse s.values slice to avoid allocation per row
	for i, colName := range s.cols {
		val := adapter.SanitizeValue(rec.Data[colName])

		// Smart Casting Logic
		if targetType, ok := s.colTypes[colName]; ok {
			// Boolean Casting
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

			// Text Casting with updated Fallback
			isText := (targetType == "character varying" || targetType == "text" || targetType == "json" || targetType == "jsonb")
			if isText {
				switch v := val.(type) {
				case []byte:
					val = string(v)
				case string:
					// Already correct
				case nil:
					val = nil
				default:
					// FALLBACK: If the target is text but the value is a number/time, 
					// convert it to string to satisfy the binary encoder.
					val = fmt.Sprintf("%v", v)
				}
			}

			// Binary Casting
			if targetType == "bytea" {
				if sVal, ok := val.(string); ok {
					val = []byte(sVal)
				}
			}
		}
		s.values[i] = val
	}
	return s.values, nil
}

func (s *batchSource) Err() error {
	return s.err
}

func (p *PostgresDestination) Commit(ctx context.Context) error { return nil }

func (p *PostgresDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsSchemaCreation: true,
	}
}