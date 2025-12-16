package resiliency

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestNetworkInterruptMatrix(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker CLI not found")
	}

	envs := getTestEnvironments(t)
	containers := map[string]string{
		"postgres": "synq-postgres",
		"mysql":    "synq-mysql",
		"mongodb":  "synq-mongo",
	}

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName { continue }

			// We now support ALL adapters, including SQLite (via file rename simulation)
			t.Run(fmt.Sprintf("%s_to_%s", srcName, destName), func(t *testing.T) {
				// For SQLite destination, we don't have a container name, pass empty
				container := ""
				if c, ok := containers[destName]; ok {
					container = c
				}
				runNetworkTest(t, srcName, srcDSN, destName, destDSN, container)
			})
		}
	}
}

func runNetworkTest(t *testing.T, srcType, srcDSN, destType, destDSN, containerName string) {
	// 1. Setup Data (5000 rows)
	setupLargeData(t, srcType, srcDSN, "large_dataset", true)
	setupLargeData(t, destType, destDSN, "large_dataset", false)

	tempDir := t.TempDir()
	
	mappings := []config.TableMapping{}
	// Drop _id for MongoDB -> SQL
	if srcType == "mongodb" && destType != "mongodb" {
		mappings = append(mappings, config.TableMapping{
			Table: "large_dataset",
			Transformations: []config.Transformation{{Column: "_id", Action: "drop"}},
		})
	}

	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      100, // Small batches ensure writes happen during interrupt
		Workers:        2,
		DLQPath:        filepath.Join(tempDir, "net_dlq.jsonl"),
		OutputPath:     filepath.Join(tempDir, "net_report.json"),
		Tables:         config.TableFilter{Include: []string{"large_dataset"}},
		Mappings:       mappings,
		AllowInsecure:  true,
	}

	// 2. Start Migration Async
	done := make(chan error)
	go func() {
		done <- orchestrator.Run(context.Background(), cfg)
	}()

	// Allow progress
	time.Sleep(2 * time.Second)

	// 3. Simulate Failure
	if destType == "sqlite" {
		// SQLite: Simulate Disk Failure by renaming the DB file
		dbPath := strings.TrimPrefix(destDSN, "sqlite://")
		t.Logf("Simulating disk failure (Renaming %s)...", dbPath)
		_ = os.Rename(dbPath, dbPath+".gone")
		
		time.Sleep(5 * time.Second)
		
		t.Logf("Recovering disk (Renaming back)...")
		_ = os.Rename(dbPath+".gone", dbPath)
	} else if containerName != "" {
		// Networked DBs: Docker Pause
		t.Logf("Pausing destination container %s...", containerName)
		_ = exec.Command("docker", "pause", containerName).Run()

		time.Sleep(5 * time.Second)

		t.Logf("Unpausing destination container %s...", containerName)
		_ = exec.Command("docker", "unpause", containerName).Run()
	}

	// 4. Verify Result
	err := <-done
	
	// We expect the migration to either succeed (recovered) or fail gracefully (no panic).
	if err == nil {
		verifyRowCount(t, destType, destDSN, "large_dataset", 5000)
	} else {
		t.Logf("Migration failed gracefully: %v", err)
	}
}

func setupLargeData(t *testing.T, dbType, dsn, table string, isSource bool) {
	ctx := context.Background()

	// MongoDB Setup
	if dbType == "mongodb" {
		client, err := mongo.Connect(ctx, options.Client().ApplyURI(dsn))
		require.NoError(t, err)
		defer client.Disconnect(ctx)
		
		coll := client.Database("test_db").Collection(table)
		_ = coll.Drop(ctx)

		if isSource {
			var docs []interface{}
			for i := 1; i <= 5000; i++ {
				docs = append(docs, bson.M{"id": i, "payload": "data"})
			}
			_, err := coll.InsertMany(ctx, docs)
			require.NoError(t, err)
		}
		return
	}

	// SQL Setup
	db := connectSQL(t, dbType, dsn)
	defer db.Close()
	
	_, err := db.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
	require.NoError(t, err)
	
	_, err = db.Exec(fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, payload TEXT)", table))
	require.NoError(t, err)
	
	if isSource {
		tx, err := db.Begin()
		require.NoError(t, err)

		// Use direct Exec inside the loop to avoid PreparedStatement lifecycle issues (Panics)
		query := fmt.Sprintf("INSERT INTO %s (id, payload) VALUES (?, ?)", table)
		if dbType == "postgres" {
			query = fmt.Sprintf("INSERT INTO %s (id, payload) VALUES ($1, $2)", table)
		}

		for i := 1; i <= 5000; i++ {
			_, err = tx.Exec(query, i, "data")
			require.NoError(t, err, "Failed to insert row %d", i)
		}
		require.NoError(t, tx.Commit())
	}
}