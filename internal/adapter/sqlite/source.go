package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings" // FIXED: Added missing import
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
	_ "modernc.org/sqlite" // FIXED: Matches your go.mod
)

type SQLiteSource struct {
	db *sql.DB

	// AUDIT FIX #14: terminal stream error capture (see StreamErrTracker).
	adapter.StreamErrTracker
}

var _ adapter.SourceAdapter = (*SQLiteSource)(nil)

var sqliteCaps = adapter.SourceCapabilities{
	HasSchema:            true,
	HasDependencies:      true,
	SupportsCursors:      false,
	SupportsParallelRead: false,
	SupportsFilters:      true,
	StreamsOrdered:       true,
}

// AUDIT FIX #4: registration removed — the single init() lives in adapter.go.

func NewSQLiteSourceFactory(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	src := &SQLiteSource{}
	if err := src.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return src, nil
}

func (s *SQLiteSource) Capabilities() adapter.SourceCapabilities { return sqliteCaps }

func (s *SQLiteSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	// FIX: Strip the protocol prefix so the driver gets a valid file path
	dsn := strings.TrimPrefix(cfg.DSN, "sqlite://")

	// FIXED: Use "sqlite" driver name for modernc.org/sqlite
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("sqlite open failed: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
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

func (s *SQLiteSource) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
	// 1. Get row count
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM \"%s\"", resource)
	err := s.db.QueryRowContext(ctx, query).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("failed to get row count for %s: %w", resource, err)
	}

	if count == 0 {
		return &adapter.ResourceEstimate{RowCount: 0, AvgRowSize: 0}, nil
	}

	// 2. Sample data to estimate average row size
	sampleQuery := fmt.Sprintf("SELECT * FROM \"%s\" LIMIT 100", resource)
	rows, err := s.db.QueryContext(ctx, sampleQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to sample data for %s: %w", resource, err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var totalSize int64
	var sampledRows int64

	readValues := make([]interface{}, len(cols))
	readPtrs := make([]interface{}, len(cols))
	for i := range readValues {
		readPtrs[i] = &readValues[i]
	}

	for rows.Next() {
		if err := rows.Scan(readPtrs...); err != nil {
			continue
		}
		sampledRows++

		// Estimate size of this row
		var rowSize int64
		for _, val := range readValues {
			if val == nil {
				continue
			}
			switch v := val.(type) {
			case string:
				rowSize += int64(len(v))
			case []byte:
				rowSize += int64(len(v))
			case int, int64, float64:
				rowSize += 8
			case bool:
				rowSize += 1
			case time.Time:
				rowSize += 24
			default:
				rowSize += int64(len(fmt.Sprintf("%v", v)))
			}
		}
		// Add map overhead: ~128 bytes per column
		rowSize += int64(len(cols) * 128)
		totalSize += rowSize
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows for %s: %w", resource, err)
	}

	avgSize := int64(0)
	if sampledRows > 0 {
		avgSize = totalSize / sampledRows
	}

	return &adapter.ResourceEstimate{
		RowCount:   count,
		AvgRowSize: avgSize,
	}, nil
}

func (s *SQLiteSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	query := `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%';`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list tables: %w", err)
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
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows: %w", err)
	}
	return resources, nil
}

func (s *SQLiteSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
	query := fmt.Sprintf("PRAGMA table_info(\"%s\")", resource)
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get schema: %w", err)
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
		var dfltValue interface{}
		if err := rows.Scan(&cid, &name, &dtype, &notnull, &dfltValue, &pk); err != nil {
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

func (s *SQLiteSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	tables, err := s.DiscoverResources(ctx)
	if err != nil {
		return nil, err
	}

	var deps []types.Dependency
	for _, tbl := range tables {
		if err := adapter.ValidateIdentifier(tbl.Name); err != nil {
			continue
		}
		query := fmt.Sprintf("PRAGMA foreign_key_list(\"%s\")", tbl.Name)
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			continue
		}
		// AUDIT FIX #9: no defer here — rows are explicitly closed at the end
		// of each iteration; a defer would accumulate until function return.
		for rows.Next() {
			var id, seq int
			var table, from, to, onUpdate, onDelete, match string
			// Scan into standard types first to avoid scan errors on modernc driver
			if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err == nil {
				deps = append(deps, types.Dependency{
					From:       tbl.Name,
					To:         table,
					Type:       "foreign_key",
					FromColumn: from,
					ToColumn:   to,
				})
			}
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterating rows: %w", err)
		}
		rows.Close()
	}
	return deps, nil
}

func (s *SQLiteSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
	out := make(chan *types.GenericBatch, 1)

	// Determine PK column for resuming
	schema, _ := s.GetResourceSchema(ctx, resource)
	pkCol := ""
	if schema != nil {
		for _, f := range schema.Fields {
			if f.IsPrimaryKey {
				pkCol = f.Name
				break
			}
		}
	}

	go func() {
		defer close(out)

		var query string
		var args []interface{}

		if pkCol != "" {
			if err := adapter.ValidateIdentifier(pkCol); err != nil {
				log.Error().Err(err).Msgf("invalid pk column for %s", resource)
				s.SetStreamErr(err)
				return
			}
		}
		if lastPK != nil && pkCol != "" {
			// RESUME LOGIC: Keyset pagination
			query = fmt.Sprintf("SELECT * FROM \"%s\" WHERE \"%s\" > ? ORDER BY \"%s\" ASC", resource, pkCol, pkCol)
			args = append(args, lastPK)
		} else {
			query = fmt.Sprintf("SELECT * FROM \"%s\"", resource)
			if pkCol != "" {
				query += fmt.Sprintf(" ORDER BY \"%s\" ASC", pkCol)
			}
		}

		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			log.Error().Err(err).Msg("failed to query table")
			s.SetStreamErr(err)
			return
		}
		defer rows.Close()

		cols, err := rows.Columns()
		if err != nil {
			log.Error().Err(err).Msg("failed to get columns")
			s.SetStreamErr(err)
			return
		}

		readValues := make([]interface{}, len(cols))
		readPtrs := make([]interface{}, len(cols))
		for i := range readValues {
			readPtrs[i] = &readValues[i]
		}

		batch := types.GetBatch()
		batch.Resource = resource
		batch.BatchID = strconv.FormatInt(time.Now().UnixNano(), 10)

		for rows.Next() {
			if err := rows.Scan(readPtrs...); err != nil {
				log.Error().Err(err).Msg("failed to scan row")
				s.SetStreamErr(err)
				types.PutBatch(batch) // AUDIT FIX #24: recycle partial batch
				return
			}

			data := types.GetMap()
			for i, col := range cols {
				val := readValues[i]
				if b, ok := val.([]byte); ok {
					val = string(b)
				}
				data[col] = val
			}

			// IDENTIFIER: Use the PK value as the record ID
			var recordID interface{}
			if pkCol != "" {
				recordID = data[pkCol]
			}

			batch.Records = append(batch.Records, types.GenericRecord{
				ID:       recordID,
				Resource: resource,
				Data:     data,
				Metadata: types.RecordMeta{SourceTimestamp: time.Now()},
			})

			if len(batch.Records) >= batchSize {
				select {
				case out <- batch:
				case <-ctx.Done():
					types.PutBatch(batch) // AUDIT FIX #24
					return
				}
				batch = types.GetBatch()
				batch.Resource = resource
				batch.BatchID = strconv.FormatInt(time.Now().UnixNano(), 10)
			}
		}
		if err := rows.Err(); err != nil {
			log.Error().Err(err).Msg("failed iterating rows; stream truncated")
			s.SetStreamErr(err)
			types.PutBatch(batch) // AUDIT FIX #24
			return
		}

		if len(batch.Records) > 0 {
			select {
			case out <- batch:
			case <-ctx.Done():
				types.PutBatch(batch) // AUDIT FIX #24
				return
			}
		} else {
			types.PutBatch(batch)
		}
	}()

	return out, nil
}