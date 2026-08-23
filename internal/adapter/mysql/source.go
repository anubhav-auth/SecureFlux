// internal/adapter/mysql/source.go
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strconv" // OPTIMIZATION: Added for fast string conversion
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	_ "github.com/go-sql-driver/mysql"
	"github.com/rs/zerolog/log"
)

type MySQLSource struct {
	db            *sql.DB
	// OPTIMIZATION: Removed local batchPool to use global types.GetBatch()
	allowInsecure bool

	// AUDIT FIX #14: terminal stream error capture (see StreamErrTracker).
	adapter.StreamErrTracker
}

// Ensure interface compliance
var _ adapter.SourceAdapter = (*MySQLSource)(nil)

// Capabilities definition for registration
var mysqlCaps = adapter.SourceCapabilities{
	HasSchema:            true,
	HasDependencies:      true,
	SupportsCursors:      false,
	SupportsParallelRead: false,
	SupportsFilters:      true,
	StreamsOrdered:       true,
}

// AUDIT FIX #4: registration removed — the single init() lives in adapter.go.

func NewMySQLSourceFactory(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	src := &MySQLSource{
		// OPTIMIZATION: No local pool initialization needed
	}
	if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
		src.allowInsecure = true
	}
	if err := src.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return src, nil
}

func (m *MySQLSource) Capabilities() adapter.SourceCapabilities {
	return mysqlCaps
}

func (m *MySQLSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := cfg.DSN

	if !m.allowInsecure {
		hasTLS := strings.Contains(dsn, "tls=")
		tlsDisabled := strings.Contains(dsn, "tls=false")
		if !hasTLS || tlsDisabled {
			return fmt.Errorf("insecure connection rejected (missing or disabled 'tls' param); use --allow-insecure to override")
		}
	}

	if strings.HasPrefix(dsn, "mysql://") {
		dsn = strings.TrimPrefix(dsn, "mysql://")
	}

	if !strings.Contains(dsn, "parseTime=true") {
		if strings.Contains(dsn, "?") {
			dsn += "&parseTime=true"
		} else {
			dsn += "?parseTime=true"
		}
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("mysql open failed: %w", err)
	}

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("mysql ping failed: %w", err)
	}

	m.db = db
	return nil
}

func (m *MySQLSource) Close() error {
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

func (m *MySQLSource) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
	// 1. Get row count
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM `%s`", resource)
	err := m.db.QueryRowContext(ctx, query).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("failed to get row count for %s: %w", resource, err)
	}

	if count == 0 {
		return &adapter.ResourceEstimate{RowCount: 0, AvgRowSize: 0}, nil
	}

	// 2. Sample data to estimate average row size
	sampleQuery := fmt.Sprintf("SELECT * FROM `%s` LIMIT 100", resource)
	rows, err := m.db.QueryContext(ctx, sampleQuery)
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
		// Add map overhead: ~128 bytes per column for map structure and interface{}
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

func (m *MySQLSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	query := `
        SELECT table_name 
        FROM information_schema.tables 
        WHERE table_schema = DATABASE() 
        AND table_type = 'BASE TABLE';`

	rows, err := m.db.QueryContext(ctx, query)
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
		resources = append(resources, types.Resource{
			Name: name,
			Type: "table",
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows: %w", err)
	}
	return resources, nil
}

func (m *MySQLSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	query := `
        SELECT column_name, data_type, is_nullable, column_key 
        FROM information_schema.columns 
        WHERE table_schema = DATABASE() 
        AND table_name = ? 
        ORDER BY ordinal_position;`

	rows, err := m.db.QueryContext(ctx, query, resource)
	if err != nil {
		return nil, fmt.Errorf("failed to get columns for %s: %w", resource, err)
	}
	defer rows.Close()

	schema := &types.Schema{
        ResourceName: resource,
        Fields:       make(map[string]types.FieldType),
        SourceSystem: "mysql", // NEW: explicitly set source dialect
    }

    for rows.Next() {
        var colName, dataType, isNullable, colKey string
        if err := rows.Scan(&colName, &dataType, &isNullable, &colKey); err != nil {
            return nil, err
        }
        schema.Fields[colName] = types.FieldType{
            Name:         colName,
            DataType:     dataType,
            IsNullable:   isNullable == "YES",
            IsPrimaryKey: colKey == "PRI",
            IsUnique:     colKey == "UNI", // NEW: Detect Unique keys
        }
    }
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows for %s: %w", resource, err)
	}
	return schema, nil
}

func (m *MySQLSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
    query := `
        SELECT 
            table_name as from_table,
            column_name as from_column,
            referenced_table_name as to_table,
            referenced_column_name as to_column,
            constraint_name
        FROM 
            information_schema.key_column_usage 
        WHERE 
            table_schema = DATABASE() 
            AND referenced_table_name IS NOT NULL;`

    rows, err := m.db.QueryContext(ctx, query)
    if err != nil {
        return nil, fmt.Errorf("failed to get foreign keys: %w", err)
    }
    defer rows.Close()

    var deps []types.Dependency
    for rows.Next() {
        var from, fromCol, to, toCol, constraintName string
        if err := rows.Scan(&from, &fromCol, &to, &toCol, &constraintName); err != nil {
            return nil, err
        }
        deps = append(deps, types.Dependency{
            From:           from,
            To:             to,
            Type:           "foreign_key",
            FromColumn:     fromCol,
            ToColumn:       toCol,
            ConstraintName: constraintName,
        })
    }
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows: %w", err)
	}
	return deps, nil
}

// FIX #3: StreamBatches now uses keyset pagination (WHERE pk > ? LIMIT ?)
// instead of loading the entire table into memory with a single SELECT *.
// This prevents OOM on large tables by only holding one batch in memory at a time.
func (m *MySQLSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	out := make(chan *types.GenericBatch, 1)

	// Determine PK column for resuming
	schema, _ := m.GetResourceSchema(ctx, resource)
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

		// FIX #3: Use keyset pagination if we have a PK column.
		// Each iteration fetches at most batchSize rows, preventing full-table memory load.
		if pkCol != "" {
			m.streamWithKeysetPagination(ctx, out, resource, pkCol, batchSize, lastPK)
		} else {
			// Fallback for tables without a PK: single query (original behavior).
			// These tables are typically small; if not, the user should add a PK.
			m.streamWithSingleQuery(ctx, out, resource, batchSize)
		}
	}()

	return out, nil
}

// streamWithKeysetPagination fetches data in bounded pages using WHERE pk > ? ORDER BY pk LIMIT ?.
// Only one page worth of rows is in memory at a time.
func (m *MySQLSource) streamWithKeysetPagination(ctx context.Context, out chan<- *types.GenericBatch, resource, pkCol string, batchSize int, lastPK interface{}) {
	if err := adapter.ValidateIdentifier(resource); err != nil || adapter.ValidateIdentifier(pkCol) != nil {
		log.Error().Err(fmt.Errorf("invalid identifier: resource=%q pk=%q", resource, pkCol)).Msg("refusing to stream")
		return
	}
	var currentPK interface{} = lastPK

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		var query string
		var args []interface{}

		if currentPK != nil {
			query = fmt.Sprintf("SELECT * FROM `%s` WHERE `%s` > ? ORDER BY `%s` ASC LIMIT ?", resource, pkCol, pkCol)
			args = []interface{}{currentPK, batchSize}
		} else {
			query = fmt.Sprintf("SELECT * FROM `%s` ORDER BY `%s` ASC LIMIT ?", resource, pkCol)
			args = []interface{}{batchSize}
		}

		rows, err := m.db.QueryContext(ctx, query, args...)
		if err != nil {
			log.Error().Err(err).Str("resource", resource).Msg("failed to query table page")
			m.SetStreamErr(err)
			return
		}

		cols, err := rows.Columns()
		if err != nil {
			log.Error().Err(err).Msg("failed to get columns")
			m.SetStreamErr(err)
			rows.Close()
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

		// FIX #12: Capture timestamp once per batch instead of per record
		batchTimestamp := time.Now()
		count := 0

		for rows.Next() {
			if err := rows.Scan(readPtrs...); err != nil {
				log.Error().Err(err).Msg("failed to scan row")
				m.SetStreamErr(err)
				rows.Close()
				types.PutBatch(batch)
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
			recordID = data[pkCol]

			batch.Records = append(batch.Records, types.GenericRecord{
				ID:       recordID,
				Resource: resource,
				Data:     data,
				Metadata: types.RecordMeta{
					SourceTimestamp: batchTimestamp,
				},
			})

			// Track the last PK for the next page
			currentPK = data[pkCol]
			count++
		}
		if err := rows.Err(); err != nil {
			log.Error().Err(err).Msg("failed iterating rows; stream truncated")
			m.SetStreamErr(err)
			types.PutBatch(batch) // AUDIT FIX #24
			return
		}
		rows.Close()

		// If no rows were fetched, we've exhausted the table
		if count == 0 {
			types.PutBatch(batch)
			return
		}

		// Send the batch
		select {
		case out <- batch:
		case <-ctx.Done():
			types.PutBatch(batch) // AUDIT FIX #24
			return
		}

		// If we got fewer rows than batchSize, this was the last page
		if count < batchSize {
			return
		}
	}
}

// streamWithSingleQuery is the fallback for tables without a primary key.
// Uses a single query but still batches records for the pipeline.
func (m *MySQLSource) streamWithSingleQuery(ctx context.Context, out chan<- *types.GenericBatch, resource string, batchSize int) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		log.Error().Err(err).Msg("refusing to stream: invalid resource name")
		m.SetStreamErr(err)
		return
	}
	query := fmt.Sprintf("SELECT * FROM `%s`", resource)

	rows, err := m.db.QueryContext(ctx, query)
	if err != nil {
		log.Error().Err(err).Str("resource", resource).Msg("failed to query table")
		m.SetStreamErr(err)
		return
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		log.Error().Err(err).Msg("failed to get columns")
		m.SetStreamErr(err)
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

	// FIX #12: Capture timestamp once per batch instead of per record
	batchTimestamp := time.Now()

	for rows.Next() {
		if err := rows.Scan(readPtrs...); err != nil {
			log.Error().Err(err).Msg("failed to scan row")
			m.SetStreamErr(err)
			types.PutBatch(batch) // AUDIT FIX #24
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

		batch.Records = append(batch.Records, types.GenericRecord{
			Resource: resource,
			Data:     data,
			Metadata: types.RecordMeta{
				SourceTimestamp: batchTimestamp,
			},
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
			batchTimestamp = time.Now()
		}
	}
	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("failed iterating rows; stream truncated")
		m.SetStreamErr(err)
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
}