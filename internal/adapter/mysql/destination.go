package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	_ "github.com/go-sql-driver/mysql"
)

type MySQLDestination struct {
	db            *sql.DB
	allowInsecure bool
}

var _ adapter.DestinationAdapter = (*MySQLDestination)(nil)

func NewMySQLDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &MySQLDestination{}
	if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
		dest.allowInsecure = true
	}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (m *MySQLDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	dsn := cfg.DSN

	if !m.allowInsecure {
		hasTLS := strings.Contains(dsn, "tls=")
		tlsDisabled := strings.Contains(dsn, "tls=false")
		if !hasTLS || tlsDisabled {
			return fmt.Errorf("insecure connection rejected; use --allow-insecure to override")
		}
	}

	if strings.HasPrefix(dsn, "mysql://") {
		dsn = strings.TrimPrefix(dsn, "mysql://")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("mysql open failed: %w", err)
	}

	// OPTIMIZATION: Configure Connection Pool
	maxConns := 25 // Default
	if val, ok := cfg.Options["max_conns"]; ok {
		if v, err := strconv.Atoi(val); err == nil && v > 0 {
			maxConns = v
		}
	}
	
	maxIdle := 5 // Default
	if val, ok := cfg.Options["max_idle_conns"]; ok {
		if v, err := strconv.Atoi(val); err == nil && v > 0 {
			maxIdle = v
		}
	}

	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxIdle)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("mysql ping failed: %w", err)
	}

	m.db = db
	return nil
}

func (m *MySQLDestination) Close() error {
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

func (m *MySQLDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	// ... (Rest of the function remains unchanged)
	query := `
		SELECT COUNT(*) 
		FROM information_schema.tables 
		WHERE table_schema = DATABASE() 
		AND table_name = ?`

	var count int
	err := m.db.QueryRowContext(ctx, query, resource).Scan(&count)
	if err != nil {
		return fmt.Errorf("failed to validate resource %s: %w", resource, err)
	}
	if count == 0 {
		return fmt.Errorf("destination table '%s' does not exist", resource)
	}
	return nil
}

func (m *MySQLDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

// WriteBatch performs an optimized bulk insert
func (m *MySQLDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	// ... (Rest of the function remains unchanged, leveraging db.BeginTx which uses the configured pool)
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	firstData := batch.Records[0].Data
	cols := make([]string, 0, len(firstData))
	for k := range firstData {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	placeholders := make([]string, len(cols))
	for i := range placeholders {
		placeholders[i] = "?"
	}
	rowPlaceholder := "(" + strings.Join(placeholders, ", ") + ")"

	var queryBuilder strings.Builder
	estSize := 100 + (len(batch.Records) * (len(rowPlaceholder) + 2))
	queryBuilder.Grow(estSize)

	queryBuilder.WriteString("INSERT INTO ")
	queryBuilder.WriteString(batch.Resource)
	queryBuilder.WriteString(" (")
	for i, col := range cols {
		if i > 0 {
			queryBuilder.WriteString(", ")
		}
		queryBuilder.WriteString("`" + col + "`")
	}
	queryBuilder.WriteString(") VALUES ")

	args := make([]interface{}, 0, len(batch.Records)*len(cols))

	for i, record := range batch.Records {
		if i > 0 {
			queryBuilder.WriteString(", ")
		}
		queryBuilder.WriteString(rowPlaceholder)

		for _, col := range cols {
			val := adapter.SanitizeValue(record.Data[col])
			args = append(args, val)
		}
	}

	_, err = tx.ExecContext(ctx, queryBuilder.String(), args...)
	if err != nil {
		return &adapter.WriteResult{
			RowsWritten: 0,
			RowsFailed:  int64(len(batch.Records)),
			Errors:      []error{err},
		}, err
	}

	if err := tx.Commit(); err != nil {
		return &adapter.WriteResult{
			RowsWritten: 0,
			RowsFailed:  int64(len(batch.Records)),
			Errors:      []error{err},
		}, fmt.Errorf("commit failed: %w", err)
	}

	return &adapter.WriteResult{
		RowsWritten: int64(len(batch.Records)),
		RowsFailed:  0,
	}, nil
}

func (m *MySQLDestination) Commit(ctx context.Context) error {
	return nil
}

func (m *MySQLDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:         true,
		SupportsTransactions:   true,
		SupportsBulkInsert:     true,
		SupportsUpsert:         false,
		SupportsSchemaCreation: false,
		SupportsIdempotent:     false,
	}
}