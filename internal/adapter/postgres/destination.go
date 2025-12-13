package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/jackc/pgx/v5"
)

type PostgresDestination struct {
	conn          *pgx.Conn
	allowInsecure bool
}

var _ adapter.DestinationAdapter = (*PostgresDestination)(nil)

func NewPostgresDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &PostgresDestination{}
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

func (p *PostgresDestination) Close() error {
	if p.conn != nil {
		return p.conn.Close(context.Background())
	}
	return nil
}

func (p *PostgresDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	query := `
		SELECT COUNT(*) 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		AND table_name = $1;`

	var count int
	err := p.conn.QueryRow(ctx, query, resource).Scan(&count)
	if err != nil {
		return fmt.Errorf("failed to validate resource %s: %w", resource, err)
	}
	if count == 0 {
		return fmt.Errorf("destination table '%s' does not exist", resource)
	}
	return nil
}

func (p *PostgresDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

func (p *PostgresDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	tx, err := p.conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	firstData := batch.Records[0].Data
	cols := make([]string, 0, len(firstData))
	for k := range firstData {
		cols = append(cols, k)
	}

	if len(cols) == 0 {
		return &adapter.WriteResult{}, nil
	}

	var queryBuilder strings.Builder
	queryBuilder.WriteString(fmt.Sprintf("INSERT INTO \"%s\" (", batch.Resource))

	for i, col := range cols {
		if i > 0 {
			queryBuilder.WriteString(", ")
		}
		queryBuilder.WriteString(fmt.Sprintf("\"%s\"", col))
	}
	queryBuilder.WriteString(") VALUES ")

	args := make([]interface{}, 0, len(batch.Records)*len(cols))
	paramCount := 1

	for rIdx, record := range batch.Records {
		if rIdx > 0 {
			queryBuilder.WriteString(", ")
		}
		queryBuilder.WriteString("(")
		for cIdx, col := range cols {
			if cIdx > 0 {
				queryBuilder.WriteString(", ")
			}
			queryBuilder.WriteString(fmt.Sprintf("$%d", paramCount))
			
			// Use the reflection-based sanitizer
			val := adapter.SanitizeValue(record.Data[col])
			args = append(args, val)
			paramCount++
		}
		queryBuilder.WriteString(")")
	}

	tag, err := tx.Exec(ctx, queryBuilder.String(), args...)
	if err != nil {
		return &adapter.WriteResult{
			RowsWritten: 0,
			RowsFailed:  int64(len(batch.Records)),
			Errors:      []error{err},
		}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return &adapter.WriteResult{
			RowsWritten: 0,
			RowsFailed:  int64(len(batch.Records)),
			Errors:      []error{err},
		}, fmt.Errorf("commit failed: %w", err)
	}

	return &adapter.WriteResult{
		RowsWritten: tag.RowsAffected(),
		RowsFailed:  0,
	}, nil
}

func (p *PostgresDestination) Commit(ctx context.Context) error {
	return nil
}

func (p *PostgresDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsUpsert:         false,
		SupportsSchemaCreation: false,
		SupportsIdempotent:     false,
	}
}