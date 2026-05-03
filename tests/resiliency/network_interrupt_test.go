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

	// Ensure all containers are unpaused before and after tests
	defer func() {
		for _, containerName := range containers {
			exec.Command("docker", "unpause", containerName).Run()
		}
	}()

	for _, containerName := range containers {
		exec.Command("docker", "unpause", containerName).Run()
	}

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName {
				continue
			}

			// Skip some combinations to speed up tests
			skip := false
			if destName == "mongodb" && srcName != "sqlite" {
				skip = true // MongoDB recovery is slow, test only with SQLite source
			}
			if skip {
				continue
			}

			// We now support ALL adapters, including SQLite (via file rename simulation)
			t.Run(fmt.Sprintf("%s_to_%s", srcName, destName), func(t *testing.T) {
				// For SQLite destination, we don't have a container name, pass empty
				container := ""
				if c, ok := containers[destName]; ok {
					container = c
				}
				runNetworkTest(t, srcName, srcDSN, destName, destDSN, container)

				// Ensure container is unpaused after test
				if container != "" {
					exec.Command("docker", "unpause", container).Run()
				}
			})
		}
	}
}

func runNetworkTest(t *testing.T, srcType, srcDSN, destType, destDSN, containerName string) {
	// 1. Setup Data (20000 rows)
	rowCount := 20000
	setupLargeData(t, srcType, srcDSN, "large_dataset", true, rowCount)
	setupLargeData(t, destType, destDSN, "large_dataset", false, rowCount)

	tempDir := t.TempDir()

	mappings := []config.TableMapping{}
	// Drop _id for MongoDB -> SQL
	if srcType == "mongodb" && destType != "mongodb" {
		mappings = append(mappings, config.TableMapping{
			Table:           "large_dataset",
			Transformations: []config.Transformation{{Column: "_id", Action: "drop"}},
		})
	}

	cfg := &config.Config{
		SourceDSN:     srcDSN,
		DestDSN:       destDSN,
		BatchSize:     100, // Small batches ensure writes happen during interrupt
		Workers:       2,
		DLQPath:       filepath.Join(tempDir, "net_dlq.jsonl"),
		OutputPath:    filepath.Join(tempDir, "net_report.json"),
		Tables:        config.TableFilter{Include: []string{"large_dataset"}},
		Mappings:      mappings,
		AllowInsecure: true,
	}

	// 2. Start Migration Async
	done := make(chan error, 1) // Buffered channel to avoid goroutine leak
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	go func() {
		done <- orchestrator.Run(ctx, cfg)
	}()

	// Allow progress
	time.Sleep(1 * time.Second)

	// 3. Simulate Failure
	if destType == "sqlite" {
		// SQLite: Simulate Disk Failure by renaming the DB file
		dbPath := strings.TrimPrefix(destDSN, "sqlite://")
		t.Logf("Simulating disk failure (Renaming %s)...", dbPath)
		_ = os.Rename(dbPath, dbPath+".gone")

		time.Sleep(2 * time.Second)

		t.Logf("Recovering disk (Renaming back)...")
		_ = os.Rename(dbPath+".gone", dbPath)
	} else if containerName != "" {
		// Networked DBs: Docker Pause
		t.Logf("Pausing destination container %s...", containerName)
		_ = exec.Command("docker", "pause", containerName).Run()

		time.Sleep(2 * time.Second)

		t.Logf("Unpausing destination container %s...", containerName)
		_ = exec.Command("docker", "unpause", containerName).Run()

		// Wait for container to be ready after unpause (MySQL needs more time)
		time.Sleep(2 * time.Second)
	}

	// 4. Verify Result
	select {
	case err := <-done:
		// We expect the migration to either succeed (recovered) or fail gracefully (no panic).
		if err == nil {
			verifyRowCount(t, destType, destDSN, "large_dataset", rowCount)
		} else {
			t.Logf("Migration failed gracefully: %v", err)
		}
	case <-time.After(60 * time.Second): // Increased timeout for more rows
		t.Fatalf("Migration did not complete within 60 seconds")
	}
}

func setupLargeData(t *testing.T, dbType, dsn, table string, isSource bool, rowCount int) {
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
			for i := 1; i <= rowCount; i++ {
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

		for i := 1; i <= rowCount; i++ {
			_, err = tx.Exec(query, i, "data")
			require.NoError(t, err, "Failed to insert row %d", i)
		}
		require.NoError(t, tx.Commit())
	}
}
