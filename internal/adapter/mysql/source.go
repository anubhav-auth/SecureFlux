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
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type MySQLSource struct {
	db            *sql.DB
	// OPTIMIZATION: Removed local batchPool to use global types.GetBatch()
	allowInsecure bool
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

func init() {
	adapter.RegisterSource("mysql", "MySQL", mysqlCaps, NewMySQLSourceFactory)
}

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
    return deps, nil
}

func (m *MySQLSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan *types.GenericBatch, error) {
	out := make(chan *types.GenericBatch, 1)

	go func() {
		defer close(out)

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

		readValues := make([]interface{}, len(cols))
		readPtrs := make([]interface{}, len(cols))
		for i := range readValues {
			readPtrs[i] = &readValues[i]
		}

		// OPTIMIZATION: Use Global Batch Pool
		batch := types.GetBatch()
		batch.Resource = resource
		// OPTIMIZATION: Use strconv for zero-allocation string
		batch.BatchID = strconv.FormatInt(time.Now().UnixNano(), 10)

		for rows.Next() {
			if err := rows.Scan(readPtrs...); err != nil {
				log.Error().Err(err).Msg("failed to scan row")
				return
			}

			// OPTIMIZATION: Use MapPool (Phase 26)
			data := types.GetMap()

			for i, col := range cols {
				val := readValues[i]

				if b, ok := val.([]byte); ok {
					val = string(b)
					if len(val.(string)) == 36 {
						if _, err := uuid.Parse(val.(string)); err == nil {
							// Valid UUID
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

			if len(batch.Records) >= batchSize {
				select {
				case out <- batch:
				case <-ctx.Done():
					return
				}
				// OPTIMIZATION: Get new batch from global pool
				batch = types.GetBatch()
				batch.Resource = resource
				batch.BatchID = strconv.FormatInt(time.Now().UnixNano(), 10)
			}
		}

		if len(batch.Records) > 0 {
			select {
			case out <- batch:
			case <-ctx.Done():
				return
			}
		} else {
			// OPTIMIZATION: Return empty batch to global pool
			types.PutBatch(batch)
		}
	}()

	return out, nil
}