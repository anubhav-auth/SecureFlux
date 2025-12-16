package postgres

import (
	"context"
	"fmt"
	"strconv" // OPTIMIZATION: Added for fast string conversion
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// PostgresSource implements adapter.SourceAdapter
type PostgresSource struct {
	conn          *pgx.Conn
	// OPTIMIZATION: Removed local batchPool to use global types.GetBatch()
	allowInsecure bool
}

// Ensure interface compliance
var _ adapter.SourceAdapter = (*PostgresSource)(nil)

func NewPostgresSource() *PostgresSource {
	return &PostgresSource{
		// OPTIMIZATION: No local pool initialization needed
	}
}

// Capabilities definition for registration
var postgresCaps = adapter.SourceCapabilities{
	HasSchema:            true,
	HasDependencies:      true,
	SupportsCursors:      true,
	SupportsParallelRead: false,
	SupportsFilters:      true,
	StreamsOrdered:       true,
}

func init() {
	adapter.RegisterSource("postgres", "PostgreSQL", postgresCaps, func(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
		src := NewPostgresSource()
		// Parse options if needed
		if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
			src.allowInsecure = true
		}
		return src, src.Connect(context.Background(), cfg)
	})
}

func (p *PostgresSource) Capabilities() adapter.SourceCapabilities {
	return postgresCaps
}

func (p *PostgresSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	// FIX: Read the option here so it works even when bypassing the factory
	if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
		p.allowInsecure = true
	}

	dsn := cfg.DSN
	pgCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("failed to parse DSN: %w", err)
	}

	// Now this check will pass because p.allowInsecure was set above
	if !p.allowInsecure && strings.Contains(dsn, "sslmode=disable") {
		return fmt.Errorf("insecure connection (sslmode=disable) rejected; use --allow-insecure to override")
	}

	conn, err := pgx.ConnectConfig(ctx, pgCfg)
	if err != nil {
		return fmt.Errorf("postgres connect failed: %w", err)
	}

	if err := conn.Ping(ctx); err != nil {
		conn.Close(ctx)
		return fmt.Errorf("postgres ping failed: %w", err)
	}

	p.conn = conn
	return nil
}

func (p *PostgresSource) Close() error {
	if p.conn != nil {
		return p.conn.Close(context.Background())
	}
	return nil
}

func (p *PostgresSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	query := `
        SELECT table_name 
        FROM information_schema.tables 
        WHERE table_schema = 'public' 
        AND table_type = 'BASE TABLE';`

	rows, err := p.conn.Query(ctx, query)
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

	rows, err := p.conn.Query(ctx, query, resource)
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

	rows, err := p.conn.Query(ctx, query)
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
	return deps, nil
}

func (p *PostgresSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) {
	out := make(chan types.GenericBatch, 1)

	go func() {
		defer close(out)

		tx, err := p.conn.Begin(ctx)
		if err != nil {
			log.Error().Err(err).Msg("failed to begin transaction for stream")
			return
		}
		defer tx.Rollback(ctx)

		cursorName := fmt.Sprintf("synq_cursor_%s", resource)
		query := fmt.Sprintf("DECLARE %s CURSOR FOR SELECT * FROM \"%s\"", cursorName, resource)
		if _, err := tx.Exec(ctx, query); err != nil {
			log.Error().Err(err).Msgf("failed to declare cursor for %s", resource)
			return
		}

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			rows, err := tx.Query(ctx, fmt.Sprintf("FETCH FORWARD %d FROM %s", batchSize, cursorName))
			if err != nil {
				log.Error().Err(err).Msg("failed to fetch batch")
				return
			}

			fds := rows.FieldDescriptions()
			cols := make([]string, len(fds))
			for i, fd := range fds {
				cols[i] = string(fd.Name)
			}

			// OPTIMIZATION: Use Global Batch Pool
			batch := types.GetBatch()
			batch.Resource = resource
			// OPTIMIZATION: Use strconv for zero-allocation string
			batch.BatchID = strconv.FormatInt(time.Now().UnixNano(), 10)

			count := 0
			for rows.Next() {
				count++
				values, err := rows.Values()
				if err != nil {
					log.Error().Err(err).Msg("failed to scan row values")
					rows.Close()
					return
				}

				// OPTIMIZATION: Use MapPool (Phase 26)
				data := types.GetMap()

				for i, col := range cols {
					val := values[i]

					// Normalize Postgres Types (UUID, etc.)
					if fds[i].DataTypeOID == 2950 { // UUID OID
						if b, ok := val.([16]uint8); ok {
							val = uuid.UUID(b).String()
						} else if bSlice, ok := val.([]byte); ok && len(bSlice) == 16 {
							var bArr [16]byte
							copy(bArr[:], bSlice)
							val = uuid.UUID(bArr).String()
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
			}
			rows.Close()

			if count == 0 {
				// OPTIMIZATION: Return empty batch to global pool
				types.PutBatch(batch)
				break
			}

			select {
			case out <- *batch:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out, nil
}