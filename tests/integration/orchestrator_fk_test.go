package integration

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
	_ "modernc.org/sqlite"
)

func TestOrchestrator_FKSchemaPrep(t *testing.T) {
	// Use SQLite for simple testing of schema prep
	srcDB := "./test_data/fk_prep_src.db"
	destDB := "./test_data/fk_prep_dest.db"
	_ = os.Remove(srcDB)
	_ = os.Remove(destDB)

	srcDSN := "sqlite://" + srcDB
	destDSN := "sqlite://" + destDB

	// 1. Setup Source with FK dependency
	// parent -> child
	srcDSNToOpen := strings.TrimPrefix(srcDSN, "sqlite://")
	db, err := sql.Open("sqlite", srcDSNToOpen)
	require.NoError(t, err)
	defer db.Close()

	_, err = db.Exec("CREATE TABLE parent (id INT PRIMARY KEY)")
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE child (id INT PRIMARY KEY, parent_id INT, FOREIGN KEY(parent_id) REFERENCES parent(id))")
	require.NoError(t, err)

	cfg := &config.Config{
		SourceDSN:        srcDSN,
		DestDSN:          destDSN,
		AutoCreateSchema: true,
		Workers:          4,
		BatchSize:        100,
		DLQPath:          "./test_data/fk_prep_failures.jsonl",
		OutputPath:       "./test_data/fk_prep_report.json",
		CheckpointPath:   "./test_data/fk_prep_state.json",
		Strategies: config.StrategiesConfig{
			Dependency: "topological",
		},
	}

	// 2. Run orchestrator
	ctx := context.Background()
	err = orchestrator.Run(ctx, cfg)
	require.NoError(t, err, "Orchestrator should succeed even with FK dependencies")

	// 3. Verify destination schema
	destDSNToOpen := strings.TrimPrefix(destDSN, "sqlite://")
	destDBConn, err := sql.Open("sqlite", destDSNToOpen)
	require.NoError(t, err)
	defer destDBConn.Close()

	var count int
	err = destDBConn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('parent', 'child')").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}
