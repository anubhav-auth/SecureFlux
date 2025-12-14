package resiliency

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestTransactionRollbackMatrix(t *testing.T) {
	envs := getTestEnvironments(t)

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName { continue }

			t.Run(fmt.Sprintf("%s_to_%s", srcName, destName), func(t *testing.T) {
				runTransactionTest(t, srcName, srcDSN, destName, destDSN)
			})
		}
	}
}

func runTransactionTest(t *testing.T, srcType, srcDSN, destType, destDSN string) {
	// Setup: 5 rows. ID 3 is too long.
	setupTxData(t, srcType, srcDSN, true)
	setupTxData(t, destType, destDSN, false)

	tempDir := t.TempDir()
	mappings := []config.TableMapping{}
	if srcType == "mongodb" && destType != "mongodb" {
		mappings = append(mappings, config.TableMapping{
			Table: "strict_limit",
			Transformations: []config.Transformation{{Column: "_id", Action: "drop"}},
		})
	}

	threshold := 0.5
	if destType == "mongodb" {
		threshold = 1.0 // See Poison Test for rationale (Partial Write + Retry = False Errors)
	}

	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      5,
		Workers:        1,
		ErrorThreshold: threshold,
		DLQPath:        filepath.Join(tempDir, "tx_dlq.jsonl"),
		OutputPath:     filepath.Join(tempDir, "tx_report.json"),
		Tables:         config.TableFilter{Include: []string{"strict_limit"}},
		Mappings:       mappings,
		AllowInsecure:  true,
	}

	err := orchestrator.Run(context.Background(), cfg)
	require.NoError(t, err)

	verifyTxData(t, destType, destDSN)
}

func setupTxData(t *testing.T, dbType, dsn string, isSource bool) {
	table := "strict_limit"
	ctx := context.Background()

	if dbType == "mongodb" {
		client, _ := mongo.Connect(ctx, options.Client().ApplyURI(dsn))
		defer client.Disconnect(ctx)
		db := client.Database("test_db")
		_ = db.Collection(table).Drop(ctx)

		if !isSource {
			// 1. Validator simulates VARCHAR(5) constraint
			jsonSchema := bson.M{"bsonType": "object", "properties": bson.M{"code": bson.M{"bsonType": "string", "maxLength": 5}}}
			opts := options.CreateCollection().SetValidator(bson.M{"$jsonSchema": jsonSchema})
			db.CreateCollection(ctx, table, opts)
			
			// 2. Unique Index prevents duplicates during Fallback retry
			db.Collection(table).Indexes().CreateOne(ctx, mongo.IndexModel{
				Keys: bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			})
		} else {
			docs := []interface{}{
				bson.M{"id": 1, "code": "OK"}, bson.M{"id": 2, "code": "OK"},
				bson.M{"id": 3, "code": "TOO_LONG"}, 
				bson.M{"id": 4, "code": "OK"}, bson.M{"id": 5, "code": "OK"},
			}
			db.Collection(table).InsertMany(ctx, docs)
		}
		return
	}

	db := connectSQL(t, dbType, dsn)
	defer db.Close()
	_, _ = db.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
	
	// Create with strict constraints
	colType := "VARCHAR(50)"
	if !isSource { 
		colType = "VARCHAR(5)" 
		if dbType == "sqlite" {
			// SQLite needs explicit CHECK for length enforcement
			colType = "TEXT CHECK(length(code) <= 5)"
		}
	}
	
	_, _ = db.Exec(fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, code %s)", table, colType))

	if isSource {
		for _, v := range []struct{id int; c string}{{1,"OK"},{2,"OK"},{3,"TOO_LONG"},{4,"OK"},{5,"OK"}} {
			db.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, '%s')", table, v.id, v.c))
		}
	}
}

func verifyTxData(t *testing.T, dbType, dsn string) {
	var ids []int
	if dbType == "mongodb" {
		client, _ := mongo.Connect(context.Background(), options.Client().ApplyURI(dsn))
		defer client.Disconnect(context.Background())
		cur, _ := client.Database("test_db").Collection("strict_limit").Find(context.Background(), bson.D{})
		for cur.Next(context.Background()) {
			var doc struct { ID int `bson:"id"` }
			cur.Decode(&doc)
			ids = append(ids, doc.ID)
		}
	} else {
		db := connectSQL(t, dbType, dsn)
		defer db.Close()
		rows, _ := db.Query("SELECT id FROM strict_limit ORDER BY id")
		for rows.Next() {
			var id int
			rows.Scan(&id)
			ids = append(ids, id)
		}
	}
	// Verify ID 3 is missing, but others remain.
	assert.ElementsMatch(t, []int{1, 2, 4, 5}, ids)
}