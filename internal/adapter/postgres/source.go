package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// PostgresSource implements adapter.SourceAdapter
// FIX #2: Uses pgxpool.Pool instead of a single pgx.Conn to enable concurrent reads.
type PostgresSource struct {
	pool          *pgxpool.Pool
	allowInsecure bool

	// AUDIT FIX #14: terminal stream error capture (see StreamErrTracker).
	adapter.StreamErrTracker
}

// Ensure interface compliance
var _ adapter.SourceAdapter = (*PostgresSource)(nil)

func NewPostgresSource() *PostgresSource {
	return &PostgresSource{}
}

// Capabilities definition for registration
// FIX #2: SupportsParallelRead is now true since we use a connection pool.
// pgUUIDOID is PostgreSQL's OID for the UUID type (used by sample decoding).
const pgUUIDOID = 2950

var postgresCaps = adapter.SourceCapabilities{
	HasSchema:            true,
	HasDependencies:      true,
	SupportsCursors:      true,
	SupportsParallelRead: true,
	SupportsFilters:      true,
	StreamsOrdered:       true,
}

// AUDIT FIX #4: registration removed — the single init() lives in adapter.go.
// Duplicate registration here made effective capabilities depend on import order.

func (p *PostgresSource) Capabilities() adapter.SourceCapabilities {
	return postgresCaps
}

func (p *PostgresSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	if adapter.InsecureTLS(cfg.Options) {
		p.allowInsecure = true
	}

	dsn := cfg.DSN
	// FIX #2: Use pgxpool.ParseConfig instead of pgx.ParseConfig
	pgCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("failed to parse DSN: %w", err)
	}

	if !p.allowInsecure && strings.Contains(dsn, "sslmode=disable") {
		return fmt.Errorf("insecure connection (sslmode=disable) rejected; use --allow-insecure to override")
	}

	// FIX #10: Configure pool sizing (matching destination adapter best practice)
	pgCfg.MaxConns = 10
	pgCfg.MinConns = 2

	pool, err := pgxpool.NewWithConfig(ctx, pgCfg)
	if err != nil {
		return fmt.Errorf("postgres connect failed: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("postgres ping failed: %w", err)
	}

	p.pool = pool
	return nil
}

func (p *PostgresSource) Close() error {
	if p.pool != nil {
		p.pool.Close()
	}
	return nil
}

func (p *PostgresSource) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
	// 1. Get row count
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM \"%s\"", resource)
	err := p.pool.QueryRow(ctx, query).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("failed to get row count for %s: %w", resource, err)
	}

	if count == 0 {
		return &adapter.ResourceEstimate{RowCount: 0, AvgRowSize: 0}, nil
	}

	// 2. Sample data to estimate average row size
	sampleQuery := fmt.Sprintf("SELECT * FROM \"%s\" LIMIT 100", resource)
	rows, err := p.pool.Query(ctx, sampleQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to sample data for %s: %w", resource, err)
	}
	defer rows.Close()

	fds := rows.FieldDescriptions()
	cols := make([]string, len(fds))
	for i, fd := range fds {
		cols[i] = string(fd.Name)
	}

	var totalSize int64
	var sampledRows int64

	values := make([]interface{}, len(cols))
	scanArgs := make([]interface{}, len(cols))
	for i := range values {
		scanArgs[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(scanArgs...); err != nil {
			continue
		}
		sampledRows++

		var rowSize int64
		for _, val := range values {
			if val == nil {
				continue
			}
			switch v := val.(type) {
			case string:
				rowSize += int64(len(v))
			case []byte:
				rowSize += int64(len(v))
			case int, int32, int64, float32, float64:
				rowSize += 8
			case bool:
				rowSize += 1
			case time.Time:
				rowSize += 24
			case [16]uint8:
				rowSize += 16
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

func (p *PostgresSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	query := `
        SELECT table_name 
        FROM information_schema.tables 
        WHERE table_schema = 'public' 
        AND table_type = 'BASE TABLE';`

	rows, err := p.pool.Query(ctx, query)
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

func (p *PostgresSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	query := `
        SELECT c.column_name, c.data_type, c.is_nullable, 
               CASE WHEN c.ordinal_position = pk.idx THEN 'YES' ELSE 'NO' END as is_pk
        FROM information_schema.columns c
        LEFT JOIN (
            SELECT kcu.table_name, kcu.column_name, kcu.ordinal_position as idx
            FROM information_schema.key_column_usage kcu
            JOIN information_schema.table_constraints tc 
              ON kcu.constraint_name = tc.constraint_name 
              AND kcu.table_schema = tc.table_schema
            WHERE tc.constraint_type = 'PRIMARY KEY'
            AND tc.table_schema = 'public'
        ) pk ON c.table_name = pk.table_name AND c.column_name = pk.column_name
        WHERE c.table_schema = 'public' 
        AND c.table_name = $1 
        ORDER BY c.ordinal_position;`

	rows, err := p.pool.Query(ctx, query, resource)
	if err != nil {
		return nil, fmt.Errorf("failed to get schema for %s: %w", resource, err)
	}
	defer rows.Close()

	schema := &types.Schema{
		ResourceName: resource,
		Fields:       make(map[string]types.FieldType),
	}

	for rows.Next() {
		var colName, dataType, isNullable, isPk string
		if err := rows.Scan(&colName, &dataType, &isNullable, &isPk); err != nil {
			return nil, err
		}
		schema.Fields[colName] = types.FieldType{
			Name:         colName,
			DataType:     dataType,
			IsNullable:   isNullable == "YES",
			IsPrimaryKey: isPk == "YES",
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows for %s: %w", resource, err)
	}
	return schema, nil
}

func (p *PostgresSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	query := `
        SELECT
            kcu.table_name as from_table,
            ccu.table_name as to_table
        FROM 
            information_schema.key_column_usage AS kcu
        JOIN 
            information_schema.table_constraints AS tc 
            ON kcu.constraint_name = tc.constraint_name 
            AND kcu.table_schema = tc.table_schema
        JOIN 
            information_schema.constraint_column_usage AS ccu 
            ON ccu.constraint_name = tc.constraint_name 
            AND ccu.table_schema = tc.table_schema
        WHERE 
            tc.constraint_type = 'FOREIGN KEY' 
            AND kcu.table_schema = 'public';`

	rows, err := p.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get dependencies: %w", err)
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
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows: %w", err)
	}
	return deps, nil
}

func (p *PostgresSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	if err := adapter.ValidateIdentifier(resource); err != nil {
		return nil, fmt.Errorf("invalid resource name: %w", err)
	}
	out := make(chan *types.GenericBatch, 1)

	// Determine PK column for resuming
	schema, _ := p.GetResourceSchema(ctx, resource)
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

		// FIX #2: Acquire a dedicated connection from the pool for this stream.
		// This allows other streams to run concurrently on separate connections.
		conn, err := p.pool.Acquire(ctx)
		if err != nil {
			log.Error().Err(err).Str("resource", resource).Msg("failed to acquire connection for stream")
			p.SetStreamErr(err)
			return
		}
		defer conn.Release()

		tx, err := conn.Begin(ctx)
		if err != nil {
			log.Error().Err(err).Msg("failed to begin transaction for stream")
			p.SetStreamErr(err)
			return
		}
		defer tx.Rollback(ctx)

		cursorName := fmt.Sprintf("synq_cursor_%s", resource)
		
		var query string
		if lastPK != nil && pkCol != "" {
			if err := adapter.ValidateIdentifier(pkCol); err != nil {
				log.Error().Err(err).Msgf("invalid pk column for %s", resource)
				p.SetStreamErr(err)
				return
			}
			// RESUME LOGIC: Start from last successful PK
			query = fmt.Sprintf("DECLARE %s CURSOR FOR SELECT * FROM \"%s\" WHERE \"%s\" > $1 ORDER BY \"%s\" ASC", cursorName, resource, pkCol, pkCol)
			if _, err := tx.Exec(ctx, query, lastPK); err != nil {
				log.Error().Err(err).Msgf("failed to declare resumable cursor for %s", resource)
				p.SetStreamErr(err)
				return
			}
		} else {
			query = fmt.Sprintf("DECLARE %s CURSOR FOR SELECT * FROM \"%s\"", cursorName, resource)
			if pkCol != "" {
				if err := adapter.ValidateIdentifier(pkCol); err != nil {
					log.Error().Err(err).Msgf("invalid pk column for %s", resource)
					p.SetStreamErr(err)
					return
				}
				query += fmt.Sprintf(" ORDER BY \"%s\" ASC", pkCol)
			}
			if _, err := tx.Exec(ctx, query); err != nil {
				log.Error().Err(err).Msgf("failed to declare cursor for %s", resource)
				p.SetStreamErr(err)
				return
			}
		}

		// OPTIMIZATION: Reusable buffers for scanning
		var cols []string
		var values []interface{}
		var scanArgs []interface{}
		var fds []pgconn.FieldDescription

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			rows, err := tx.Query(ctx, fmt.Sprintf("FETCH FORWARD %d FROM %s", batchSize, cursorName))
			if err != nil {
				log.Error().Err(err).Msg("failed to fetch batch")
				p.SetStreamErr(err)
				return
			}

			// Initialize buffers on first fetch or if schema changed (unlikely in one table)
			if cols == nil {
				fds = rows.FieldDescriptions()
				cols = make([]string, len(fds))
				values = make([]interface{}, len(fds))
				scanArgs = make([]interface{}, len(fds))
				for i, fd := range fds {
					cols[i] = string(fd.Name)
					scanArgs[i] = &values[i]
				}
			}

			batch := types.GetBatch()
			batch.Resource = resource
			batch.BatchID = strconv.FormatInt(time.Now().UnixNano(), 10)

			// FIX #12: Capture timestamp once per batch instead of per record
			batchTimestamp := time.Now()

			count := 0
			for rows.Next() {
				count++
				
				if err := rows.Scan(scanArgs...); err != nil {
					log.Error().Err(err).Msg("failed to scan row values")
					p.SetStreamErr(err)
					rows.Close()
					return
				}

				data := types.GetMap()

				for i, col := range cols {
					val := values[i]

					// Normalize Postgres Types (UUID, etc.)
					if fds[i].DataTypeOID == pgUUIDOID {
						switch v := val.(type) {
						case [16]uint8:
							val = uuid.UUID(v).String()
						case []byte:
							if len(v) == 16 {
								var bArr [16]byte
								copy(bArr[:], v)
								val = uuid.UUID(bArr).String()
							}
						}
					}

					data[col] = val
				}

				// IDENTIFIER: Use the PK value as the record ID for checkpointing
				var recordID interface{}
				if pkCol != "" {
					recordID = data[pkCol]
				}

				batch.Records = append(batch.Records, types.GenericRecord{
					ID:       recordID,
					Resource: resource,
					Data:     data,
					Metadata: types.RecordMeta{
						SourceTimestamp: batchTimestamp,
					},
				})
			}
			if err := rows.Err(); err != nil {
				log.Error().Err(err).Msg("failed iterating rows; stream truncated")
				p.SetStreamErr(err)
				return
			}
			rows.Close()

			if count == 0 {
				types.PutBatch(batch)
				break
			}

			select {
			case out <- batch: // Send pointer directly
			case <-ctx.Done():
				return
			}
		}
	}()

	return out, nil
}