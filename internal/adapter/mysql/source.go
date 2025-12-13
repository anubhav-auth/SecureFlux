// internal/adapter/mysql/source.go
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type MySQLSource struct {
	db            *sql.DB
	batchPool     *types.BatchPool
	allowInsecure bool
}

// Ensure interface compliance
var _ adapter.SourceAdapter = (*MySQLSource)(nil)

func init() {
	adapter.RegisterSource("mysql", "MySQL", NewMySQLSourceFactory)
}

func NewMySQLSourceFactory(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	src := &MySQLSource{
		batchPool: types.NewBatchPool(),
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
	return adapter.SourceCapabilities{
		HasSchema:            true,
		HasDependencies:      true,
		SupportsCursors:      false, // MySQL uses client-side iteration, not explicit cursors like PG
		SupportsParallelRead: false,
		SupportsFilters:      true,
		StreamsOrdered:       true,
	}
}

func (m *MySQLSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := cfg.DSN

	// Security Check
	if !m.allowInsecure {
		hasTLS := strings.Contains(dsn, "tls=")
		tlsDisabled := strings.Contains(dsn, "tls=false")
		if !hasTLS || tlsDisabled {
			return fmt.Errorf("insecure connection rejected (missing or disabled 'tls' param); use --allow-insecure to override")
		}
	}

	// Normalize DSN (strip scheme)
	if strings.HasPrefix(dsn, "mysql://") {
		dsn = strings.TrimPrefix(dsn, "mysql://")
	}

	// Ensure parseTime is enabled for correct time.Time scanning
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
		}
	}
	return schema, nil
}

func (m *MySQLSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	query := `
		SELECT 
			table_name as from_table, 
			referenced_table_name as to_table 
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
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			return nil, err
		}
		deps = append(deps, types.Dependency{
			From: from,
			To:   to,
			Type: "foreign_key",
		})
	}
	return deps, nil
}

func (m *MySQLSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) {
	out := make(chan types.GenericBatch, 1)

	go func() {
		defer close(out)

		// MySQL streaming relies on standard Rows iteration.
		// For huge datasets, proper connection configuration (net_write_timeout, etc.) is vital,
		// but Go's standard driver handles basic streaming well via Next().
		query := fmt.Sprintf("SELECT * FROM `%s`", resource)
		rows, err := m.db.QueryContext(ctx, query)
		if err != nil {
			log.Error().Err(err).Msg("failed to query table")
			return
		}
		defer rows.Close()

		cols, err := rows.Columns()
		if err != nil {
			log.Error().Err(err).Msg("failed to get columns")
			return
		}

		// Prepare scanning buffers
		// We use []interface{} pointers to scan generic data
		readValues := make([]interface{}, len(cols))
		readPtrs := make([]interface{}, len(cols))
		for i := range readValues {
			readPtrs[i] = &readValues[i]
		}

		batch := m.batchPool.Get()
		batch.Resource = resource
		batch.BatchID = fmt.Sprintf("%d", time.Now().UnixNano())

		for rows.Next() {
			if err := rows.Scan(readPtrs...); err != nil {
				log.Error().Err(err).Msg("failed to scan row")
				return
			}

			// Map to GenericRecord Data
			data := make(map[string]interface{}, len(cols))
			for i, col := range cols {
				val := readValues[i]

				// MySQL driver specific handling
				// []byte is returned for text/char types unless parseTime=true is used for dates
				if b, ok := val.([]byte); ok {
					// Convert []byte to string for generic JSON compatibility
					val = string(b)
					
					// Attempt basic UUID detection if it looks like one (36 chars)
					if len(val.(string)) == 36 {
						if _, err := uuid.Parse(val.(string)); err == nil {
							// It's valid UUID string, keep it as is
						}
					}
				}
				
				data[col] = val
			}

			batch.Records = append(batch.Records, types.GenericRecord{
				Resource: resource,
				Data:     data,
				Metadata: types.RecordMeta{
					SourceTimestamp: time.Now(),
				},
			})

			// Flush if batch full
			if len(batch.Records) >= batchSize {
				select {
				case out <- *batch:
				case <-ctx.Done():
					return
				}
				// Get new batch
				batch = m.batchPool.Get()
				batch.Resource = resource
				batch.BatchID = fmt.Sprintf("%d", time.Now().UnixNano())
			}
		}

		// Flush remaining
		if len(batch.Records) > 0 {
			select {
			case out <- *batch:
			case <-ctx.Done():
				return
			}
		} else {
			// Return unused batch to pool
			m.batchPool.Put(batch)
		}
	}()

	return out, nil
}