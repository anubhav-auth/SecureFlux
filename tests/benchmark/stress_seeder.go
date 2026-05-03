package benchmark

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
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

// ScaleFactor 0.01 = ~300,000 Rows Total
const ScaleFactor = 0.01

// ExpectedRowVolume returns the exact number of rows generated based on the seeding logic.
// It accounts for fixed-size tables (audit_logs) and scaled tables separately.
func ExpectedRowVolume() int64 {
	// Fixed rows: customer_segments (100) + shipping_providers (1000) + audit_logs (100,000)
	fixedRows := int64(100 + 1000 + 100_000)
	
	// Scaled rows base sum: products + customers + orders + shipments + order_items
	// 50k + 1M + 4M + 5M + 10M = 20,050,000
	scaledRowsBase := int64(20_050_000)
	
	return fixedRows + int64(float64(scaledRowsBase)*ScaleFactor)
}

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
		rng:    rand.New(rand.NewSource(42)),
	}
}

func (s *StressSeeder) Setup(t testing.TB) {
	s.prepareSQLite(t)
	if s.Scheme == "mongodb" {
		s.setupMongo(t, true)
	} else {
		s.setupSQL(t, true)
	}
}

func (s *StressSeeder) SetupSchema(t testing.TB) {
	s.prepareSQLite(t)
	if s.Scheme == "mongodb" {
		s.setupMongo(t, false)
	} else {
		s.setupSQL(t, false)
	}
}

// prepareSQLite cleans up old files AND ensures the directory exists
func (s *StressSeeder) prepareSQLite(t testing.TB) {
	if s.Scheme == "sqlite" {
		path := strings.Replace(s.DSN, "sqlite://", "", 1)
		// Remove query params if any
		if idx := strings.Index(path, "?"); idx != -1 {
			path = path[:idx]
		}

		// FIX: Ensure the directory exists before creating the file
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("Failed to create SQLite directory %s: %v", dir, err)
		}

		// Try removing the main db file
		_ = os.Remove(path)
		// Remove potential WAL/SHM files if they exist
		_ = os.Remove(path + "-wal")
		_ = os.Remove(path + "-shm")
		t.Logf("🧹 Cleaned up and prepared SQLite path: %s", path)
	}
}

// --- SQL Implementation ---

func (s *StressSeeder) setupSQL(t testing.TB, withData bool) {
	db, err := sql.Open(s.getDriver(), s.getCleanDSN())
	require.NoError(t, err)
	defer db.Close()

	// FIX: Set connection limits to prevent exhaustion
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	// FIX: Retry mechanism to handle "unexpected EOF" or startup jitter
	var pingErr error
	for i := 0; i < 10; i++ {
		if pingErr = db.Ping(); pingErr == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	require.NoError(t, pingErr, "Failed to connect to database %s after retries", s.Scheme)

	tables := []string{"order_items", "shipments", "orders", "products", "shipping_providers", "customers", "customer_segments", "audit_logs"}
	
	// FIX: Disable FK checks during cleanup to handle existing constraints from previous failed runs
	if s.Scheme == "mysql" {
		s.execSQL(t, db, "SET FOREIGN_KEY_CHECKS = 0")
		defer s.execSQL(t, db, "SET FOREIGN_KEY_CHECKS = 1")
	} else if s.Scheme == "postgres" {
		s.execSQL(t, db, "SET session_replication_role = 'replica'")
		defer s.execSQL(t, db, "SET session_replication_role = 'origin'")
	}

	for _, tbl := range tables {
		if s.Scheme == "postgres" {
			s.execSQL(t, db, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", tbl))
		} else {
			s.execSQL(t, db, fmt.Sprintf("DROP TABLE IF EXISTS %s", tbl))
		}
	}

	s.execSQL(t, db, `CREATE TABLE customer_segments (id INT PRIMARY KEY, name VARCHAR(50))`)
	s.execSQL(t, db, `CREATE TABLE shipping_providers (id INT PRIMARY KEY, name VARCHAR(100))`)
	s.execSQL(t, db, `CREATE TABLE audit_logs (id INT PRIMARY KEY, msg VARCHAR(255))`)

	blobType := "BLOB"
	if s.Scheme == "postgres" {
		blobType = "BYTEA"
	}
	s.execSQL(t, db, fmt.Sprintf(`CREATE TABLE products (id INT PRIMARY KEY, sku_uuid VARCHAR(36), unit_price DECIMAL(18,9), image_data %s)`, blobType))

	s.execSQL(t, db, `CREATE TABLE customers (id INT PRIMARY KEY, segment_id INT, email VARCHAR(255), ssn VARCHAR(20), credit_card VARCHAR(20), preferences TEXT, is_active BOOLEAN, created_at TIMESTAMP, filler VARCHAR(100))`)
	s.execSQL(t, db, `CREATE TABLE orders (id INT PRIMARY KEY, customer_id INT, provider_id INT, status VARCHAR(50), shipping_cost DECIMAL(8,2))`)
	s.execSQL(t, db, `CREATE TABLE shipments (id INT PRIMARY KEY, order_id INT, tracking_code VARCHAR(100))`)
	s.execSQL(t, db, `CREATE TABLE order_items (id INT PRIMARY KEY, order_id INT, product_id INT)`)

	if withData {
		s.bulkInsertSQL(t, db, "customer_segments", 100, 2)
		s.bulkInsertSQL(t, db, "shipping_providers", 1000, 2)
		s.bulkInsertSQL(t, db, "products", int(50000*ScaleFactor), 4)
		s.bulkInsertSQL(t, db, "customers", int(1000000*ScaleFactor), 9)
		s.bulkInsertSQL(t, db, "orders", int(4000000*ScaleFactor), 5)
		s.bulkInsertSQL(t, db, "shipments", int(5000000*ScaleFactor), 3)
		s.bulkInsertSQL(t, db, "order_items", int(10000000*ScaleFactor), 3)
		s.bulkInsertSQL(t, db, "audit_logs", 100000, 2)
	} else {
		t.Logf("Initialized Empty Schema in %s", s.Scheme)
	}
}

func (s *StressSeeder) bulkInsertSQL(t testing.TB, db *sql.DB, table string, count int, cols int) {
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

		if end%50000 == 0 {
			t.Logf("  -> %s: %d / %d rows seeded...", table, end, count)
		}
	}
	t.Logf("✅ Finished seeding SQL Table %s", table)
}

func (s *StressSeeder) execSQL(t testing.TB, db *sql.DB, query string) {
	_, err := db.Exec(query)
	require.NoError(t, err, "Failed to execute DDL: %s", query)
}

// --- MongoDB Implementation ---

func (s *StressSeeder) setupMongo(t testing.TB, withData bool) {
	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(s.DSN))
	require.NoError(t, err)
	defer client.Disconnect(ctx)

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

	if withData {
		s.bulkInsertMongo(t, db, "customer_segments", 100)
		s.bulkInsertMongo(t, db, "shipping_providers", 1000)
		s.bulkInsertMongo(t, db, "products", int(50000*ScaleFactor))
		s.bulkInsertMongo(t, db, "customers", int(1000000*ScaleFactor))
		s.bulkInsertMongo(t, db, "orders", int(4000000*ScaleFactor))
		s.bulkInsertMongo(t, db, "shipments", int(5000000*ScaleFactor))
		s.bulkInsertMongo(t, db, "order_items", int(10000000*ScaleFactor))
		s.bulkInsertMongo(t, db, "audit_logs", 100000)
	} else {
		t.Logf("Initialized Empty Collections in Mongo")
	}
}

func (s *StressSeeder) bulkInsertMongo(t testing.TB, db *mongo.Database, collection string, count int) {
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
			row := s.generateRowData(collection, j)
			doc := s.mapRowToBSON(collection, row)
			docs = append(docs, doc)
		}

		_, err := coll.InsertMany(ctx, docs)
		require.NoError(t, err, "Failed to insert batch into mongo collection %s", collection)

		if end%50000 == 0 {
			t.Logf("  -> %s: %d / %d docs seeded...", collection, end, count)
		}
	}
	t.Logf("✅ Finished seeding Mongo Collection %s", collection)
}

func (s *StressSeeder) mapRowToBSON(table string, row []interface{}) bson.M {
	doc := bson.M{}
	get := func(i int) interface{} {
		if i < len(row) {
			return row[i]
		}
		return nil
	}

	switch table {
	case "customer_segments":
		doc["id"] = get(0); doc["name"] = get(1)
	case "shipping_providers":
		doc["id"] = get(0); doc["name"] = get(1)
	case "products":
		doc["id"] = get(0); doc["sku_uuid"] = get(1); doc["unit_price"] = get(2); doc["image_data"] = get(3)
	case "customers":
		doc["id"] = get(0); doc["segment_id"] = get(1); doc["email"] = get(2); doc["ssn"] = get(3)
		doc["credit_card"] = get(4); doc["preferences"] = get(5); doc["is_active"] = get(6); doc["created_at"] = get(7); doc["filler"] = get(8)
	case "orders":
		doc["id"] = get(0); doc["customer_id"] = get(1); doc["provider_id"] = get(2); doc["status"] = get(3); doc["shipping_cost"] = get(4)
	case "shipments":
		doc["id"] = get(0); doc["order_id"] = get(1); doc["tracking_code"] = get(2)
	case "order_items":
		doc["id"] = get(0); doc["order_id"] = get(1); doc["product_id"] = get(2)
	case "audit_logs":
		doc["id"] = get(0); doc["msg"] = get(1)
	}
	return doc
}

func (s *StressSeeder) generateRowData(table string, id int) []interface{} {
	switch table {
	case "customer_segments":
		return []interface{}{id, fmt.Sprintf("Segment %d", id)}
	case "shipping_providers":
		return []interface{}{id, fmt.Sprintf("Provider %d", id)}
	case "products":
		uuid := fmt.Sprintf("%08x-0000-0000-0000-000000000000", id)
		price := float64(s.rng.Intn(10000)) / 100.0
		blob := make([]byte, 128)
		s.rng.Read(blob)
		return []interface{}{id, uuid, price, blob}
	case "customers":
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
		custId := s.rng.Intn(int(1000000 * ScaleFactor))
		provId := s.rng.Intn(1000)
		return []interface{}{id, custId, provId, "PENDING", 10.50}
	case "shipments":
		orderId := s.rng.Intn(int(4000000 * ScaleFactor))
		tracking := fmt.Sprintf("TRK-%d", id)
		return []interface{}{id, orderId, tracking}
	case "order_items":
		orderId := s.rng.Intn(int(4000000 * ScaleFactor))
		prodId := s.rng.Intn(int(50000 * ScaleFactor))
		return []interface{}{id, orderId, prodId}
	case "audit_logs":
		return []interface{}{id, "system log entry"}
	default:
		return []interface{}{id}
	}
}

// ValidateDataIntegrity checks that data was migrated and relationships (Foreign Keys) are preserved.
func (s *StressSeeder) ValidateDataIntegrity(t testing.TB) {
	if s.Scheme == "mongodb" {
		s.validateMongo(t)
		return
	}

	db, err := sql.Open(s.getDriver(), s.getCleanDSN())
	require.NoError(t, err)
	defer db.Close()

	// 1. Verify Row Counts (Sample check for orders)
	expectedOrders := int(4000000 * ScaleFactor)
	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM orders").Scan(&count)
	require.NoError(t, err)
	require.Equal(t, expectedOrders, count, "Row count mismatch in orders")

	// 2. Verify Referential Integrity (Sample: Orders -> Customers)
	// Every order must have a valid customer_id. 
	// We check for "orphans" (orders with customer_id that don't exist in customers table).
	var orphans int
	query := "SELECT COUNT(*) FROM orders o LEFT JOIN customers c ON o.customer_id = c.id WHERE c.id IS NULL"
	err = db.QueryRow(query).Scan(&orphans)
	require.NoError(t, err)
	require.Equal(t, 0, orphans, "Referential integrity broken: found %d orphaned orders", orphans)

	// 3. Verify Complex Relationship (OrderItems -> Orders -> Customers)
	var validJoinCount int
	query = "SELECT COUNT(oi.id) FROM order_items oi JOIN orders o ON oi.order_id = o.id JOIN customers c ON o.customer_id = c.id"
	err = db.QueryRow(query).Scan(&validJoinCount)
	require.NoError(t, err)
	require.Greater(t, validJoinCount, 0, "Data join failed: relations not preserved")

	t.Logf("✅ Data Integrity Validated for %s: Relations preserved.", s.Scheme)
}

func (s *StressSeeder) validateMongo(t testing.TB) {
	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(s.DSN))
	require.NoError(t, err)
	defer client.Disconnect(ctx)

	dbName := "stress_db"
	if strings.Contains(s.DSN, "/") {
		parts := strings.Split(s.DSN, "/")
		if len(parts) > 3 {
			dbName = strings.Split(parts[len(parts)-1], "?")[0]
		}
	}
	db := client.Database(dbName)

	// Verify Row Count
	expectedOrders := int64(4000000 * ScaleFactor)
	count, err := db.Collection("orders").EstimatedDocumentCount(ctx)
	require.NoError(t, err)
	require.Equal(t, expectedOrders, count)

	t.Logf("✅ Data Integrity Validated for Mongo: Documents preserved.")
}

func (s *StressSeeder) getDriver() string {
	if s.Scheme == "postgres" { return "pgx" }
	if s.Scheme == "sqlite" { return "sqlite" }
	return "mysql"
}

func (s *StressSeeder) getCleanDSN() string {
	if s.Scheme == "postgres" {
		return s.DSN
	}
	dsn := strings.Replace(s.DSN, s.Scheme+"://", "", 1)

	// FIX: MySQL requires parseTime=true to handle time.Time correctly
	if s.Scheme == "mysql" && !strings.Contains(dsn, "parseTime") {
		if strings.Contains(dsn, "?") {
			dsn += "&parseTime=true"
		} else {
			dsn += "?parseTime=true"
		}
	}
	return dsn
}

func (s *StressSeeder) postgresRebind(query string) string {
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