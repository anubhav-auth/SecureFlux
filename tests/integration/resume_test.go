package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	// Drivers
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	// Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
)

func connectSQL(t *testing.T, dbType, dsn string) *sql.DB {
	driver := "sqlite"
	cleanDSN := strings.TrimPrefix(dsn, "sqlite://")
	db, err := sql.Open(driver, cleanDSN)
	require.NoError(t, err, "Failed to open SQL connection")
	return db
}

func TestMigrationResume_SQLiteToSQLite(t *testing.T) {
	srcDB := "./test_data/resume_src.db"
	destDB := "./test_data/resume_dest.db"
	stateFile := "./test_data/resume_state.json"

	_ = os.Remove(srcDB)
	_ = os.Remove(destDB)
	_ = os.Remove(stateFile)

	srcDSN := "sqlite://" + srcDB
	destDSN := "sqlite://" + destDB

	// 1. Setup Source with 5000 rows
	seeder := NewSeeder(srcDSN)
	seeder.SetupDB(t, false) // creates all_types
	
	db := connectSQL(t, "sqlite", srcDSN)
	for i := 1; i <= 5000; i++ {
		_, err := db.Exec("INSERT INTO all_types (id, col_varchar) VALUES (?, ?)", i, fmt.Sprintf("Row %d", i))
		require.NoError(t, err)
	}
	db.Close()

	cfg := &config.Config{
		SourceDSN:        srcDSN,
		DestDSN:          destDSN,
		BatchSize:        10, 
		Workers:          1,
		CheckpointPath:   stateFile,
		AutoCreateSchema: true,
		OutputPath:       "./test_data/resume_report.json",
		DLQPath:          "./test_data/resume_failures.jsonl",
	}

	// 2. Run migration with a cancellation after ~100ms
	ctx, cancel := context.WithCancel(context.Background())
	
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	var err error
	err = orchestrator.Run(ctx, cfg)
	t.Logf("First migration ended with error: %v", err)

	// Verify partial progress
	destConn := connectSQL(t, "sqlite", destDSN)
	var count int
	_ = destConn.QueryRow("SELECT COUNT(*) FROM all_types").Scan(&count)
	destConn.Close()

	if count == 0 {
		t.Fatalf("No rows were migrated in the first phase. Error: %v", err)
	}
	assert.Greater(t, count, 0, "Some rows should have been migrated")
	assert.Less(t, count, 5000, "Migration should have been interrupted")

	// Check state file
	stateData, err := os.ReadFile(stateFile)
	require.NoError(t, err)
	var state types.MigrationState
	err = json.Unmarshal(stateData, &state)
	require.NoError(t, err)
	
	rs := state.Resources["all_types"]
	assert.True(t, rs.Status == types.StatusInProgress || rs.Status == types.StatusFailed, "Status should be in_progress or failed")
	assert.NotNil(t, rs.LastPK)

	// 3. Resume Migration
	t.Logf("Resuming migration from PK: %v (type %T)", rs.LastPK, rs.LastPK)
	resCtx := context.Background()
	err = orchestrator.Run(resCtx, cfg)
	require.NoError(t, err)

	// 4. Verify Final Result
	destConn = connectSQL(t, "sqlite", destDSN)
	_ = destConn.QueryRow("SELECT COUNT(*) FROM all_types").Scan(&count)
	destConn.Close()

	t.Logf("Final count after resume: %d", count)
	assert.Equal(t, 5000, count, "All 5000 rows should be present after resume")

	// Verify state file shows completion
	stateData, _ = os.ReadFile(stateFile)
	json.Unmarshal(stateData, &state)
	assert.Equal(t, types.StatusCompleted, state.Resources["all_types"].Status)
}

func TestMigrationResume_MongoToMongo(t *testing.T) {
	srcDSN := "mongodb://user:password@localhost:27017/test_db?authSource=admin"
	destDSN := "mongodb://user:password@localhost:27017/dest_db?authSource=admin"
	stateFile := "./test_data/resume_mongo_state.json"

	_ = os.Remove(stateFile)

	// 1. Setup Source with 100K docs. The interrupt must reliably land
	// MID-MIGRATION: mongo->mongo copies ~100K+ docs/sec, so smaller sets
	// (500/5000) finished entirely inside the 500ms cancel window and the
	// "interrupted" premise never engaged.
	ctx := context.Background()
	client, _ := mongo.Connect(ctx, options.Client().ApplyURI(srcDSN))
	db := client.Database("test_db")
	_ = db.Collection("resume_test").Drop(ctx)

	const totalDocs = 100000
	coll := db.Collection("resume_test")
	batch := make([]interface{}, 0, 10000)
	for i := 1; i <= totalDocs; i++ {
		batch = append(batch, bson.M{"_id": i, "val": fmt.Sprintf("Doc %d", i)})
		if len(batch) == 10000 {
			_, err := coll.InsertMany(ctx, batch)
			require.NoError(t, err)
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		_, err := coll.InsertMany(ctx, batch)
		require.NoError(t, err)
	}
	client.Disconnect(ctx)

	// Setup Dest
	dClient, _ := mongo.Connect(ctx, options.Client().ApplyURI(destDSN))
	_ = dClient.Database("dest_db").Collection("resume_test").Drop(ctx)
	dClient.Disconnect(ctx)

	cfg := &config.Config{
		SourceDSN:        srcDSN,
		DestDSN:          destDSN,
		BatchSize:        10,
		Workers:          1,
		CheckpointPath:   stateFile,
		AutoCreateSchema: true,
		OutputPath:       "./test_data/resume_mongo_report.json",
		DLQPath:          "./test_data/resume_mongo_failures.jsonl",
		Tables: config.TableFilter{
			Include: []string{"resume_test"},
		},
	}

	// 2. Run migration with cancellation
	mCtx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(500 * time.Millisecond)
		cancel()
	}()

	_ = orchestrator.Run(mCtx, cfg)

	// Verify partial progress
	dClient, _ = mongo.Connect(ctx, options.Client().ApplyURI(destDSN))
	count, _ := dClient.Database("dest_db").Collection("resume_test").CountDocuments(ctx, bson.D{})
	dClient.Disconnect(ctx)

	assert.Greater(t, count, int64(0), "Some docs should have been migrated")
	assert.Less(t, count, int64(totalDocs), "Migration should have been interrupted")

	// 3. Resume
	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// 4. Verify Final
	dClient, _ = mongo.Connect(ctx, options.Client().ApplyURI(destDSN))
	count, _ = dClient.Database("dest_db").Collection("resume_test").CountDocuments(ctx, bson.D{})
	dClient.Disconnect(ctx)

	assert.Equal(t, int64(totalDocs), count, "All docs should be present after resume")
}
