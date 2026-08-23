package resiliency

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestPoisonRowMatrix(t *testing.T) {
	envs := getTestEnvironments(t)

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName { continue }

			t.Run(fmt.Sprintf("%s_to_%s", srcName, destName), func(t *testing.T) {
				runPoisonTest(t, srcName, srcDSN, destName, destDSN)
			})
		}
	}
}

func runPoisonTest(t *testing.T, srcType, srcDSN, destType, destDSN string) {
	setupPoisonData(t, srcType, srcDSN, "poison_users", true)
	setupPoisonData(t, destType, destDSN, "poison_users", false) 

	tempDir := t.TempDir()
	dlqPath := filepath.Join(tempDir, fmt.Sprintf("poison_%s_%s.jsonl", srcType, destType))
	
	mappings := []config.TableMapping{}
	// Drop _id for MongoDB->SQL to avoid schema errors
	if srcType == "mongodb" && destType != "mongodb" {
		mappings = append(mappings, config.TableMapping{
			Table: "poison_users",
			Transformations: []config.Transformation{{Column: "_id", Action: "drop"}},
		})
	}

	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      10, 
		Workers:        1,
		ErrorThreshold: 0.5,
		DLQPath:        dlqPath,
		OutputPath:     filepath.Join(tempDir, "report.json"),
		Tables:         config.TableFilter{Include: []string{"poison_users"}},
		Mappings:       mappings,
		AllowInsecure:  true,
	}

	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	// Verify Data: 10 rows total (1 pre-existing + 9 migrated)
	verifyRowCount(t, destType, destDSN, "poison_users", 10)
	
	// Verify DLQ: Duplicate key violations are treated as idempotent skips,
	// not poison rows. DLQ should be empty.
	verifyDLQCount(t, dlqPath, 0)
}

func setupPoisonData(t *testing.T, dbType, dsn, table string, isSource bool) {
	ctx := context.Background()

	if dbType == "mongodb" {
		client, _ := mongo.Connect(ctx, options.Client().ApplyURI(dsn))
		defer client.Disconnect(ctx)
		coll := client.Database("test_db").Collection(table)
		_ = coll.Drop(ctx)

		if isSource {
			var docs []interface{}
			for i := 1; i <= 10; i++ {
				docs = append(docs, bson.M{"id": i, "email": fmt.Sprintf("user%d@test.com", i)})
			}
			coll.InsertMany(ctx, docs)
		} else {
			// Create Unique Index on 'id' to force collision
			coll.Indexes().CreateOne(ctx, mongo.IndexModel{
				Keys: bson.D{{Key: "id", Value: 1}}, 
				Options: options.Index().SetUnique(true),
			})
			coll.InsertOne(ctx, bson.M{"id": 5, "email": "existing@test.com"})
		}
		return
	}

	db := connectSQL(t, dbType, dsn)
	defer db.Close()
	_, _ = db.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
	_, _ = db.Exec(fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, email VARCHAR(100))", table))

	if isSource {
		for i := 1; i <= 10; i++ {
			db.Exec(fmt.Sprintf("INSERT INTO %s (id, email) VALUES (%d, 'user%d@test.com')", table, i, i))
		}
	} else {
		db.Exec(fmt.Sprintf("INSERT INTO %s (id, email) VALUES (5, 'existing@test.com')", table))
	}
}