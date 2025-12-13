package tests

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"

	// Register All Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"

	// Drivers
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	MongoDSN_Src  = "mongodb://user:password@localhost:27017/src_mongo?authSource=admin"
	MongoDSN_Dest = "mongodb://user:password@localhost:27017/dest_mongo?authSource=admin"
	PgDSN         = "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	// MySQL DSN for driver (no scheme) and Synq (with scheme)
	MySqlDSN_Driver = "user:password@tcp(localhost:3306)/dest_db?parseTime=true"
	MySqlDSN_Synq   = "mysql://user:password@tcp(localhost:3306)/dest_db?parseTime=true"
	SQLiteDSN       = "sqlite://test_mongo_integ.db"
)

func TestMongoCrossAdapterMatrix(t *testing.T) {
	ctx := context.Background()

	// --- GLOBAL SETUP ---
	// 1. Mongo Clients
	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(MongoDSN_Src))
	require.NoError(t, err)
	defer mongoClient.Disconnect(ctx)
	
	// Reset Mongo DBs
	mongoClient.Database("src_mongo").Drop(ctx)
	mongoClient.Database("dest_mongo").Drop(ctx)

	// 2. SQL Clients (for setup/verification)
	pgDB, _ := sql.Open("pgx", PgDSN)
	defer pgDB.Close()
	
	mysqlDB, _ := sql.Open("mysql", MySqlDSN_Driver)
	defer mysqlDB.Close()

	// Clean SQLite
	os.Remove("test_mongo_integ.db")
	sqliteDB, _ := sql.Open("sqlite", "test_mongo_integ.db")
	defer sqliteDB.Close()

	// --- Helper: Run Migration ---
	runMigration := func(t *testing.T, src, dest string, table string) {
		cfg := &config.Config{
			SourceDSN:     src,
			DestDSN:       dest,
			BatchSize:     100,
			Workers:       1,
			AllowInsecure: true,
			Tables:        config.TableFilter{Include: []string{table}},
			OutputPath:    "mongo_matrix_report.json",
			DLQPath:       "mongo_matrix_failures.jsonl",
			Quiet:         true,
		}
		err := orchestrator.Run(ctx, cfg)
		require.NoError(t, err, "Migration from %s to %s failed", src, dest)
	}

	// ==========================================
	// GROUP A: Sources -> MongoDB
	// ==========================================

	t.Run("Postgres -> MongoDB", func(t *testing.T) {
		tableName := "from_pg"
		// Setup Source
		pgDB.Exec("DROP TABLE IF EXISTS " + tableName)
		pgDB.Exec("CREATE TABLE " + tableName + " (id SERIAL PRIMARY KEY, name TEXT, created_at TIMESTAMP)")
		pgDB.Exec("INSERT INTO " + tableName + " (name, created_at) VALUES ('PG_Row', '2023-01-01 10:00:00')")

		runMigration(t, PgDSN, MongoDSN_Dest, tableName)

		// Verify Dest
		res := mongoClient.Database("dest_mongo").Collection(tableName).FindOne(ctx, bson.M{"name": "PG_Row"})
		require.NoError(t, res.Err())
		var doc bson.M
		res.Decode(&doc)
		assert.Equal(t, "PG_Row", doc["name"])
	})

	t.Run("MySQL -> MongoDB", func(t *testing.T) {
		tableName := "from_mysql"
		// Setup Source
		mysqlDB.Exec("DROP TABLE IF EXISTS " + tableName)
		mysqlDB.Exec("CREATE TABLE " + tableName + " (id INT PRIMARY KEY, title VARCHAR(50), active TINYINT(1))")
		mysqlDB.Exec("INSERT INTO " + tableName + " VALUES (1, 'MySQL_Row', 1)")

		runMigration(t, MySqlDSN_Synq, MongoDSN_Dest, tableName)

		// Verify Dest
		res := mongoClient.Database("dest_mongo").Collection(tableName).FindOne(ctx, bson.M{"title": "MySQL_Row"})
		require.NoError(t, res.Err())
		var doc bson.M
		res.Decode(&doc)
		assert.NotNil(t, doc["active"])
	})

	t.Run("SQLite -> MongoDB", func(t *testing.T) {
		tableName := "from_sqlite"
		// Setup Source
		sqliteDB.Exec("DROP TABLE IF EXISTS " + tableName)
		sqliteDB.Exec("CREATE TABLE " + tableName + " (id INTEGER PRIMARY KEY, note TEXT)")
		sqliteDB.Exec("INSERT INTO " + tableName + " (id, note) VALUES (99, 'SQLite_Row')")

		runMigration(t, SQLiteDSN, MongoDSN_Dest, tableName)

		// Verify Dest
		res := mongoClient.Database("dest_mongo").Collection(tableName).FindOne(ctx, bson.M{"id": int64(99)})
		require.NoError(t, res.Err())
		var doc bson.M
		res.Decode(&doc)
		assert.Equal(t, "SQLite_Row", doc["note"])
	})

	t.Run("MongoDB -> MongoDB", func(t *testing.T) {
		collName := "from_mongo"
		// Setup Source
		srcColl := mongoClient.Database("src_mongo").Collection(collName)
		srcColl.InsertOne(ctx, bson.M{"_id": "mongo_id_1", "data": "Mongo_Row", "tags": []string{"a", "b"}})

		runMigration(t, MongoDSN_Src, MongoDSN_Dest, collName)

		// Verify Dest
		res := mongoClient.Database("dest_mongo").Collection(collName).FindOne(ctx, bson.M{"_id": "mongo_id_1"})
		require.NoError(t, res.Err())
		var doc bson.M
		res.Decode(&doc)
		assert.Equal(t, "Mongo_Row", doc["data"])
		// Verify Array preservation
		vals, _ := doc["tags"].(bson.A)
		assert.Equal(t, "a", vals[0])
	})

	// ==========================================
	// GROUP B: MongoDB -> Destinations
	// ==========================================
	
	// Prepare Common Source Data in Mongo
	srcCommon := "mongo_common_src"
	mongoClient.Database("src_mongo").Collection(srcCommon).InsertOne(ctx, bson.M{
		"username": "hybrid_user",
		"age":      42,
		"meta":     bson.M{"login": "google"}, // Nested Object
	})

	t.Run("MongoDB -> Postgres", func(t *testing.T) {
		// Setup Dest Schema (Postgres requires schema)
		// FIX: Added _id column to handle Mongo's implicit ID field
		pgDB.Exec("DROP TABLE IF EXISTS " + srcCommon)
		pgDB.Exec("CREATE TABLE " + srcCommon + " (_id TEXT, username TEXT, age INT, meta TEXT)")

		runMigration(t, MongoDSN_Src, PgDSN, srcCommon)

		// Verify
		var age int
		var meta string
		err := pgDB.QueryRow("SELECT age, meta FROM "+srcCommon+" WHERE username='hybrid_user'").Scan(&age, &meta)
		require.NoError(t, err)
		assert.Equal(t, 42, age)
		assert.Contains(t, meta, "login") // Verify generic map->string conversion
	})

	t.Run("MongoDB -> MySQL", func(t *testing.T) {
		// Setup Dest Schema
		// FIX: Added _id column
		mysqlDB.Exec("DROP TABLE IF EXISTS " + srcCommon)
		mysqlDB.Exec("CREATE TABLE " + srcCommon + " (_id VARCHAR(50), username VARCHAR(100), age INT, meta TEXT)")

		runMigration(t, MongoDSN_Src, MySqlDSN_Synq, srcCommon)

		// Verify
		var age int
		err := mysqlDB.QueryRow("SELECT age FROM "+srcCommon+" WHERE username='hybrid_user'").Scan(&age)
		require.NoError(t, err)
		assert.Equal(t, 42, age)
	})

	t.Run("MongoDB -> SQLite", func(t *testing.T) {
		// Setup Dest Schema
		// FIX: Added _id column
		sqliteDB.Exec("DROP TABLE IF EXISTS " + srcCommon)
		sqliteDB.Exec("CREATE TABLE " + srcCommon + " (_id TEXT, username TEXT, age INTEGER, meta TEXT)")

		runMigration(t, MongoDSN_Src, SQLiteDSN, srcCommon)

		// Verify
		var age int
		err := sqliteDB.QueryRow("SELECT age FROM "+srcCommon+" WHERE username='hybrid_user'").Scan(&age)
		require.NoError(t, err)
		assert.Equal(t, 42, age)
	})
}