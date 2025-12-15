package benchmark

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ScaleFactor allows scaling down the 20M rows for quick CI checks (0.01) or full stress (1.0)
const ScaleFactor = 1.0

type StressSeeder struct {
	DSN    string
	Scheme string
	rng    *rand.Rand
}

func NewStressSeeder(dsn string) *StressSeeder {
	scheme := strings.Split(dsn, "://")[0]
	return &StressSeeder{
		DSN:    dsn,
		Scheme: scheme,
		rng:    rand.New(rand.NewSource(42)), // Deterministic seed for consistent benchmarks
	}
}

func (s *StressSeeder) Setup(t *testing.T) {
	if s.Scheme == "mongodb" {
		s.setupMongo(t)
	} else {
		s.setupSQL(t)
	}
}

// --- SQL Implementation ---

func (s *StressSeeder) setupSQL(t *testing.T) {
	db, err := sql.Open(s.getDriver(), s.getCleanDSN())
	require.NoError(t, err)
	defer db.Close()

	// 1. DDL: Drop and Create Tables
	// We drop in reverse dependency order to avoid FK errors
	tables := []string{"order_items", "shipments", "orders", "products", "shipping_providers", "customers", "customer_segments", "audit_logs"}
	for _, tbl := range tables {
		s.execSQL(t, db, fmt.Sprintf("DROP TABLE IF EXISTS %s", tbl))
	}

	// 2. Schema Creation
	// Standard Types
	s.execSQL(t, db, `CREATE TABLE customer_segments (id INT PRIMARY KEY, name VARCHAR(50))`)
	s.execSQL(t, db, `CREATE TABLE shipping_providers (id INT PRIMARY KEY, name VARCHAR(100))`)
	s.execSQL(t, db, `CREATE TABLE audit_logs (id INT PRIMARY KEY, msg VARCHAR(255))`)

	// BLOB/Binary Handling (Postgres uses BYTEA)
	blobType := "BLOB"
	if s.Scheme == "postgres" {
		blobType = "BYTEA"
	}
	s.execSQL(t, db, fmt.Sprintf(`CREATE TABLE products (id INT PRIMARY KEY, sku_uuid VARCHAR(36), unit_price DECIMAL(18,9), image_data %s)`, blobType))

	// Mixed Types: Boolean, Timestamp, Text
	// Note: Modernc SQLite handles Boolean/Timestamp as numeric/text automatically.
	s.execSQL(t, db, `CREATE TABLE customers (id INT PRIMARY KEY, segment_id INT, email VARCHAR(255), ssn VARCHAR(20), credit_card VARCHAR(20), preferences TEXT, is_active BOOLEAN, created_at TIMESTAMP, filler VARCHAR(100))`)

	s.execSQL(t, db, `CREATE TABLE orders (id INT PRIMARY KEY, customer_id INT, provider_id INT, status VARCHAR(50), shipping_cost DECIMAL(8,2))`)
	s.execSQL(t, db, `CREATE TABLE shipments (id INT PRIMARY KEY, order_id INT, tracking_code VARCHAR(100))`)
	s.execSQL(t, db, `CREATE TABLE order_items (id INT PRIMARY KEY, order_id INT, product_id INT)`)

	// 3. Data Population (Batch Inserts)
	// count matches the 20M row plan. cols must match schema above.
	s.bulkInsertSQL(t, db, "customer_segments", 100, 2)
	s.bulkInsertSQL(t, db, "shipping_providers", 1000, 2)
	s.bulkInsertSQL(t, db, "products", int(50000*ScaleFactor), 4)
	s.bulkInsertSQL(t, db, "customers", int(1000000*ScaleFactor), 9)
	s.bulkInsertSQL(t, db, "orders", int(4000000*ScaleFactor), 5)
	s.bulkInsertSQL(t, db, "shipments", int(5000000*ScaleFactor), 3)
	s.bulkInsertSQL(t, db, "order_items", int(10000000*ScaleFactor), 3)
	s.bulkInsertSQL(t, db, "audit_logs", 100000, 2)
}

func (s *StressSeeder) bulkInsertSQL(t *testing.T, db *sql.DB, table string, count int, cols int) {
	batchSize := 2000
	placeholders := "(" + strings.Repeat("?,", cols-1) + "?)"

	t.Logf("Starting seed for SQL Table %s: %d rows", table, count)

	for i := 0; i < count; i += batchSize {
		end := i + batchSize
		if end > count {
			end = count
		}

		var args []interface{}
		var valueStrings []string

		for j := i; j < end; j++ {
			valueStrings = append(valueStrings, placeholders)
			args = append(args, s.generateRowData(table, j)...)
		}

		stmt := fmt.Sprintf("INSERT INTO %s VALUES %s", table, strings.Join(valueStrings, ","))
		if s.Scheme == "postgres" {
			stmt = s.postgresRebind(stmt)
		}

		_, err := db.Exec(stmt, args...)
		require.NoError(t, err, "Failed to insert batch into %s", table)

		// Progress Log every 100k rows to monitor liveness
		if end%100000 == 0 {
			t.Logf("  -> %s: %d / %d rows seeded...", table, end, count)
		}
	}
	t.Logf("✅ Finished seeding SQL Table %s", table)
}

func (s *StressSeeder) execSQL(t *testing.T, db *sql.DB, query string) {
	_, err := db.Exec(query)
	require.NoError(t, err, "Failed to execute DDL: %s", query)
}

// --- MongoDB Implementation ---

func (s *StressSeeder) setupMongo(t *testing.T) {
	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(s.DSN))
	require.NoError(t, err)
	defer client.Disconnect(ctx)

	// Assume generic DB name for testing if not in DSN
	dbName := "stress_db"
	if strings.Contains(s.DSN, "/") {
		parts := strings.Split(s.DSN, "/")
		if len(parts) > 3 {
			dbName = strings.Split(parts[len(parts)-1], "?")[0]
		}
	}
	db := client.Database(dbName)

	collections := []string{"customer_segments", "shipping_providers", "products", "customers", "orders", "shipments", "order_items", "audit_logs"}

	for _, c := range collections {
		_ = db.Collection(c).Drop(ctx)
	}

	// Populate using the same counts as SQL
	s.bulkInsertMongo(t, db, "customer_segments", 100)
	s.bulkInsertMongo(t, db, "shipping_providers", 1000)
	s.bulkInsertMongo(t, db, "products", int(50000*ScaleFactor))
	s.bulkInsertMongo(t, db, "customers", int(1000000*ScaleFactor))
	s.bulkInsertMongo(t, db, "orders", int(4000000*ScaleFactor))
	s.bulkInsertMongo(t, db, "shipments", int(5000000*ScaleFactor))
	s.bulkInsertMongo(t, db, "order_items", int(10000000*ScaleFactor))
	s.bulkInsertMongo(t, db, "audit_logs", 100000)
}

func (s *StressSeeder) bulkInsertMongo(t *testing.T, db *mongo.Database, collection string, count int) {
	ctx := context.Background()
	batchSize := 2000
	coll := db.Collection(collection)

	t.Logf("Starting seed for Mongo Collection %s: %d docs", collection, count)

	for i := 0; i < count; i += batchSize {
		end := i + batchSize
		if end > count {
			end = count
		}

		var docs []interface{}
		for j := i; j < end; j++ {
			// Convert slice data to BSON map
			row := s.generateRowData(collection, j)
			doc := s.mapRowToBSON(collection, row)
			docs = append(docs, doc)
		}

		_, err := coll.InsertMany(ctx, docs)
		require.NoError(t, err, "Failed to insert batch into mongo collection %s", collection)

		// Progress Log every 100k rows
		if end%100000 == 0 {
			t.Logf("  -> %s: %d / %d docs seeded...", collection, end, count)
		}
	}
	t.Logf("✅ Finished seeding Mongo Collection %s", collection)
}

// mapRowToBSON converts the slice-based row data into a map for MongoDB
func (s *StressSeeder) mapRowToBSON(table string, row []interface{}) bson.M {
	doc := bson.M{}

	// Helper to safely get value or nil
	get := func(i int) interface{} {
		if i < len(row) {
			return row[i]
		}
		return nil
	}

	switch table {
	case "customer_segments":
		doc["id"] = get(0)
		doc["name"] = get(1)
	case "shipping_providers":
		doc["id"] = get(0)
		doc["name"] = get(1)
	case "products":
		doc["id"] = get(0)
		doc["sku_uuid"] = get(1)
		doc["unit_price"] = get(2)
		doc["image_data"] = get(3)
	case "customers":
		doc["id"] = get(0)
		doc["segment_id"] = get(1)
		doc["email"] = get(2)
		doc["ssn"] = get(3)
		doc["credit_card"] = get(4)
		doc["preferences"] = get(5)
		doc["is_active"] = get(6)
		doc["created_at"] = get(7)
		doc["filler"] = get(8)
	case "orders":
		doc["id"] = get(0)
		doc["customer_id"] = get(1)
		doc["provider_id"] = get(2)
		doc["status"] = get(3)
		doc["shipping_cost"] = get(4)
	case "shipments":
		doc["id"] = get(0)
		doc["order_id"] = get(1)
		doc["tracking_code"] = get(2)
	case "order_items":
		doc["id"] = get(0)
		doc["order_id"] = get(1)
		doc["product_id"] = get(2)
	case "audit_logs":
		doc["id"] = get(0)
		doc["msg"] = get(1)
	}
	return doc
}

// --- Data Generation ---

func (s *StressSeeder) generateRowData(table string, id int) []interface{} {
	switch table {
	case "customer_segments":
		return []interface{}{id, fmt.Sprintf("Segment %d", id)}

	case "shipping_providers":
		return []interface{}{id, fmt.Sprintf("Provider %d", id)}

	case "products":
		// id, sku_uuid, unit_price, image_data (BLOB)
		uuid := fmt.Sprintf("%08x-0000-0000-0000-000000000000", id)
		price := float64(s.rng.Intn(10000)) / 100.0
		// Generate 128 bytes of dummy binary data
		blob := make([]byte, 128)
		s.rng.Read(blob)
		return []interface{}{id, uuid, price, blob}

	case "customers":
		// id, segment_id, email, ssn, credit_card, preferences, is_active, created_at, filler
		segId := s.rng.Intn(100)
		email := fmt.Sprintf("User_%d@Example.com", id)
		ssn := fmt.Sprintf("%03d-%02d-%04d", s.rng.Intn(900), s.rng.Intn(90), s.rng.Intn(9000))
		cc := fmt.Sprintf("4%015d", int64(id))
		prefs := `{"newsletter": true, "theme": "dark"}`

		isActive := s.rng.Intn(2) == 1
		createdAt := time.Now().Add(time.Duration(-s.rng.Intn(10000)) * time.Hour)

		filler := strings.Repeat("x", 100)
		return []interface{}{id, segId, email, ssn, cc, prefs, isActive, createdAt, filler}

	case "orders":
		// id, customer_id, provider_id, status, shipping_cost
		custId := s.rng.Intn(1000000)
		provId := s.rng.Intn(1000)
		return []interface{}{id, custId, provId, "PENDING", 10.50}

	case "shipments":
		// id, order_id, tracking_code
		orderId := s.rng.Intn(4000000)
		tracking := fmt.Sprintf("TRK-%d", id)
		return []interface{}{id, orderId, tracking}

	case "order_items":
		// id, order_id, product_id
		orderId := s.rng.Intn(4000000)
		prodId := s.rng.Intn(50000)
		return []interface{}{id, orderId, prodId}

	case "audit_logs":
		return []interface{}{id, "system log entry"}

	default:
		return []interface{}{id}
	}
}

// --- Helpers ---

func (s *StressSeeder) getDriver() string {
	if s.Scheme == "postgres" {
		return "pgx"
	}
	if s.Scheme == "sqlite" {
		return "sqlite"
	}
	return "mysql"
}

func (s *StressSeeder) getCleanDSN() string {
	if s.Scheme == "postgres" {
		return s.DSN
	}
	return strings.Replace(s.DSN, s.Scheme+"://", "", 1)
}

func (s *StressSeeder) postgresRebind(query string) string {
	// Replaces ? with $1, $2, etc.
	parts := strings.Split(query, "?")
	var sb strings.Builder
	for i, p := range parts {
		sb.WriteString(p)
		if i < len(parts)-1 {
			sb.WriteString(fmt.Sprintf("$%d", i+1))
		}
	}
	return sb.String()
}