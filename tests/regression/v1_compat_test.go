// tests/regression/v1_compat_test.go
package regression

import (
	"context"
	"database/sql"           // Added
	"encoding/json"
	"os"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/jackc/pgx/v5" // Added
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	// Register adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
)

// Helper struct for parsing report
type SummaryReport struct {
	Status   string `json:"status"`
	Totals   struct {
		RowsRead    int64 `json:"rows_read"`
		RowsWritten int64 `json:"rows_written"`
		RowsFailed  int64 `json:"rows_failed"`
	} `json:"totals"`
	Tables []struct {
		Name string `json:"name"`
	} `json:"tables"`
}

func TestRegression_V1_HappyPath(t *testing.T) {
	SetupV1Schema(t)
	PopulateV1Data(t)

	cfg := &config.Config{
		SourceDSN:      SourceDSN,
		DestDSN:        "mysql://" + DestDSN,
		BatchSize:      500,
		Workers:        4,
		ErrorThreshold: 0.05,
		DLQPath:        "v1_regression_dlq.jsonl",
		OutputPath:     "v1_regression_report.json",
		AllowInsecure:  true,
		Strategies: config.StrategiesConfig{
			Dependency: "topological",
		},
	}

	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// 1. Verify Report Output
	file, err := os.ReadFile(cfg.OutputPath)
	require.NoError(t, err)
	var report SummaryReport
	err = json.Unmarshal(file, &report)
	require.NoError(t, err)

	assert.Equal(t, "completed", report.Status)
	assert.Equal(t, int64(10000), report.Totals.RowsWritten)
	assert.Equal(t, int64(0), report.Totals.RowsFailed)

	// 2. Verify FK Order (Topological)
	tableOrder := make(map[string]int)
	for i, tbl := range report.Tables {
		tableOrder[tbl.Name] = i
	}
	assert.Less(t, tableOrder["table1"], tableOrder["table2"], "Table 1 must migrate before Table 2")
	assert.Less(t, tableOrder["table9"], tableOrder["table10"], "Table 9 must migrate before Table 10")
}

func TestRegression_V1_FailureIsolation(t *testing.T) {
	SetupV1Schema(t)
	PopulateV1Data(t)
	SetupPoisonData(t)

	cfg := &config.Config{
		SourceDSN:      SourceDSN,
		DestDSN:        "mysql://" + DestDSN,
		BatchSize:      100,
		Workers:        1,
		ErrorThreshold: 0.1,
		DLQPath:        "v1_failure_dlq.jsonl",
		OutputPath:     "v1_failure_report.json",
		AllowInsecure:  true,
	}

	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// Verify DLQ Content
	dlqContent, err := os.ReadFile(cfg.DLQPath)
	require.NoError(t, err)
	assert.Contains(t, string(dlqContent), "Duplicate entry")
	assert.Contains(t, string(dlqContent), "root_1")

	// Verify Report Status
	file, err := os.ReadFile(cfg.OutputPath)
	require.NoError(t, err)
	var report SummaryReport
	json.Unmarshal(file, &report)
	assert.Equal(t, "completed_with_warnings", report.Status)
	assert.Equal(t, int64(1), report.Totals.RowsFailed)
}

func TestRegression_V1_Transformations(t *testing.T) {
	SetupV1Schema(t)
	ctx := context.Background()
	conn, _ := pgx.Connect(ctx, SourceDSN)
	defer conn.Close(ctx)
	
	conn.Exec(ctx, "DELETE FROM table1")
	conn.Exec(ctx, "INSERT INTO table1 (data) VALUES ('MixedCaseString')")

	cfg := &config.Config{
		SourceDSN:     SourceDSN,
		DestDSN:       "mysql://" + DestDSN,
		BatchSize:     100,
		AllowInsecure: true,
		DLQPath:       "transform_dlq.jsonl",
		OutputPath:    "transform_report.json",
		Mappings: []config.TableMapping{
			{
				Table: "table1",
				Transformations: []config.Transformation{
					{Column: "data", Action: "lowercase"},
				},
			},
		},
	}

	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// Verify MySQL Data
	db, _ := sql.Open("mysql", DestDSN)
	defer db.Close()
	var val string
	db.QueryRow("SELECT data FROM table1 LIMIT 1").Scan(&val)
	assert.Equal(t, "mixedcasestring", val, "Lowercase transformation failed")
}