package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	_ "modernc.org/sqlite" // Pure Go SQLite driver
)

type SQLiteSource struct {
	db        *sql.DB
	batchPool *types.BatchPool
}

func NewSQLiteSourceFactory(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	src := &SQLiteSource{
		batchPool: types.NewBatchPool(),
	}
	if err := src.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return src, nil
}

func (s *SQLiteSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := strings.TrimPrefix(cfg.DSN, "sqlite://")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("sqlite open failed: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("sqlite ping failed: %w", err)
	}
	s.db = db
	return nil
}

func (s *SQLiteSource) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *SQLiteSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	query := `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var resources []types.Resource
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		resources = append(resources, types.Resource{Name: name, Type: "table"})
	}
	return resources, nil
}

func (s *SQLiteSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	// SQLite PRAGMA returns: cid, name, type, notnull, dflt_value, pk
	query := fmt.Sprintf("PRAGMA table_info('%s')", resource)
	rows, err := s.db.QueryContext(ctx, query)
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
		var notnull int
		var dflt interface{}
		var pk int
		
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

func (s *SQLiteSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	tables, err := s.DiscoverResources(ctx)
	if err != nil {
		return nil, err
	}

	var deps []types.Dependency
	for _, t := range tables {
		// PRAGMA foreign_key_list(table) returns: id, seq, table, from, to, on_update, on_delete, match
		// We only need the referenced 'table'.
		query := fmt.Sprintf("PRAGMA foreign_key_list('%s')", t.Name)
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		
		seen := make(map[string]bool)
		for rows.Next() {
			var id, seq int
			var toTable, fromCol, toCol, onUp, onDel, match string
			if err := rows.Scan(&id, &seq, &toTable, &fromCol, &toCol, &onUp, &onDel, &match); err != nil {
				rows.Close()
				return nil, err
			}
			
			if !seen[toTable] {
				deps = append(deps, types.Dependency{
					From: t.Name, // This table depends on...
					To:   toTable, // ...this target table
					Type: "foreign_key",
				})
				seen[toTable] = true
			}
		}
		rows.Close()
	}
	return deps, nil
}

func (s *SQLiteSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) {
	out := make(chan types.GenericBatch, 1)
	
	go func() {
		defer close(out)
		
		query := fmt.Sprintf("SELECT * FROM '%s'", resource)
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			return 
		}
		defer rows.Close()
		
		cols, _ := rows.Columns()
		readVals := make([]interface{}, len(cols))
		readPtrs := make([]interface{}, len(cols))
		for i := range readVals {
			readPtrs[i] = &readVals[i]
		}

		batch := s.batchPool.Get()
		batch.Resource = resource
		batch.BatchID = fmt.Sprintf("%d", time.Now().UnixNano())

		for rows.Next() {
			rows.Scan(readPtrs...)
			data := make(map[string]interface{})
			for i, col := range cols {
				// Dereference pointers if needed, or take value
				val := readVals[i]
				if b, ok := val.([]byte); ok {
					// Convert bytes to string for TEXT columns to be safe JSON
					// (Optimization: check schema type if available)
					val = string(b)
				}
				data[col] = val
			}
			
			batch.Records = append(batch.Records, types.GenericRecord{
				Resource: resource,
				Data:     data,
			})

			if len(batch.Records) >= batchSize {
				select {
				case out <- *batch:
				case <-ctx.Done():
					return
				}
				batch = s.batchPool.Get()
				batch.Resource = resource
				batch.BatchID = fmt.Sprintf("%d", time.Now().UnixNano())
			}
		}
		
		if len(batch.Records) > 0 {
			out <- *batch
		} else {
			s.batchPool.Put(batch)
		}
	}()
	
	return out, nil
}

func (s *SQLiteSource) Capabilities() adapter.SourceCapabilities {
	return adapter.SourceCapabilities{
		HasSchema:       true,
		HasDependencies: true,
		SupportsCursors: false, // SQLite uses standard iteration
	}
}