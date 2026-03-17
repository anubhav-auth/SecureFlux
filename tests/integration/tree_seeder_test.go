package integration

import (
	"database/sql"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	_ "github.com/go-sql-driver/mysql"
)

type TreeSeeder struct {
	db     *sql.DB
	scheme string
	rng    *rand.Rand
}

func NewTreeSeeder(db *sql.DB, scheme string) *TreeSeeder {
	return &TreeSeeder{db: db, scheme: scheme, rng: rand.New(rand.NewSource(42))}
}

func (s *TreeSeeder) Clean(t testing.TB) {
	tables := []string{
		"audit_logs", "reviews", "payments", "order_items", "orders",
		"product_tags", "inventory", "addresses", "discount_codes",
		"products", "warehouses", "customers", "suppliers", "brands",
		"tags", "categories",
	}

	if s.scheme == "mysql" {
		s.db.Exec("SET FOREIGN_KEY_CHECKS = 0")
	}

	for _, tbl := range tables {
		var stmt string
		if s.scheme == "postgres" {
			stmt = fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", tbl)
		} else {
			stmt = fmt.Sprintf("TRUNCATE TABLE %s", tbl)
		}
		_, err := s.db.Exec(stmt)
		if err != nil {
			t.Logf("⚠️  Could not clean table %s: %v (may not exist yet)", tbl, err)
		}
	}

	if s.scheme == "mysql" {
		s.db.Exec("SET FOREIGN_KEY_CHECKS = 1")
	}

	fmt.Println("🧹 Database cleaned.")
}

func (s *TreeSeeder) Setup(t testing.TB) {
	// Drop in child-first order to respect FK constraints
	tables := []string{
		"audit_logs", "reviews", "payments", "order_items", "orders",
		"product_tags", "inventory", "addresses", "discount_codes",
		"products", "warehouses", "customers", "suppliers", "brands",
		"tags", "categories",
	}

	if s.scheme == "mysql" {
		s.db.Exec("SET FOREIGN_KEY_CHECKS = 0")
	}
	for _, tbl := range tables {
		stmt := fmt.Sprintf("DROP TABLE IF EXISTS %s", tbl)
		if s.scheme == "postgres" {
			stmt += " CASCADE"
		}
		s.db.Exec(stmt)
	}
	if s.scheme == "mysql" {
		s.db.Exec("SET FOREIGN_KEY_CHECKS = 1")
	}

	s.createTables(t)
	s.Clean(t)
	s.seedData(t)
}

func (s *TreeSeeder) createTables(t testing.TB) {
	blobType, jsonType := "BLOB", "TEXT"
	if s.scheme == "postgres" {
		blobType = "BYTEA"
		jsonType = "JSONB"
	}

	// Self-referencing tree — no FK on parent_id yet, seeded manually
	s.exec(t, `CREATE TABLE categories (
		id         INT PRIMARY KEY,
		parent_id  INT,
		name       VARCHAR(100),
		slug       VARCHAR(120) UNIQUE,
		depth      TINYINT DEFAULT 0,
		is_visible BOOLEAN DEFAULT TRUE,
		FOREIGN KEY (parent_id) REFERENCES categories(id)
	)`)

	s.exec(t, fmt.Sprintf(`CREATE TABLE brands (
		id           INT PRIMARY KEY,
		name         VARCHAR(100),
		metadata     %s,
		logo_blob    %s,
		founded_year SMALLINT,
		rating       FLOAT,
		is_verified  BOOLEAN DEFAULT FALSE
	)`, jsonType, blobType))

	s.exec(t, fmt.Sprintf(`CREATE TABLE suppliers (
		id           INT PRIMARY KEY,
		name         VARCHAR(100),
		contact_info %s,
		account_code CHAR(10),
		credit_limit DECIMAL(15,2),
		currency     CHAR(3) DEFAULT 'INR',
		joined_date  DATE,
		is_active    BOOLEAN DEFAULT TRUE
	)`, jsonType))

	s.exec(t, `CREATE TABLE warehouses (
		id        INT PRIMARY KEY,
		name      VARCHAR(100),
		location  VARCHAR(255),
		latitude  DECIMAL(9,6),
		longitude DECIMAL(9,6),
		capacity  INT,
		is_active BOOLEAN DEFAULT TRUE
	)`)

	s.exec(t, `CREATE TABLE tags (
		id    INT PRIMARY KEY,
		label VARCHAR(50) UNIQUE,
		color CHAR(7)
	)`)

	s.exec(t, fmt.Sprintf(`CREATE TABLE products (
		id              INT PRIMARY KEY,
		category_id     INT,
		brand_id        INT,
		supplier_id     INT,
		name            VARCHAR(255),
		sku             VARCHAR(50) UNIQUE,
		price           DECIMAL(12,4),
		cost_price      DECIMAL(12,4),
		weight_kg       FLOAT,
		description     TEXT,
		specs_json      %s,
		image_preview   %s,
		is_discontinued BOOLEAN DEFAULT FALSE,
		stock_status    VARCHAR(20) DEFAULT 'IN_STOCK',
		created_at      DATE,
		updated_at      TIMESTAMP,
		FOREIGN KEY (category_id) REFERENCES categories(id),
		FOREIGN KEY (brand_id)    REFERENCES brands(id),
		FOREIGN KEY (supplier_id) REFERENCES suppliers(id)
	)`, jsonType, blobType))

	s.exec(t, `CREATE TABLE product_tags (
		product_id INT NOT NULL,
		tag_id     INT NOT NULL,
		PRIMARY KEY (product_id, tag_id),
		FOREIGN KEY (product_id) REFERENCES products(id),
		FOREIGN KEY (tag_id)     REFERENCES tags(id)
	)`)

	s.exec(t, `CREATE TABLE inventory (
		product_id     INT NOT NULL,
		warehouse_id   INT NOT NULL,
		stock_count    INT DEFAULT 0,
		reserved_count INT DEFAULT 0,
		last_restock   TIMESTAMP,
		restock_level  SMALLINT DEFAULT 10,
		PRIMARY KEY (product_id, warehouse_id),
		FOREIGN KEY (product_id)   REFERENCES products(id),
		FOREIGN KEY (warehouse_id) REFERENCES warehouses(id)
	)`)

	s.exec(t, fmt.Sprintf(`CREATE TABLE customers (
		id               INT PRIMARY KEY,
		first_name       VARCHAR(50),
		last_name        VARCHAR(50),
		email            VARCHAR(100) UNIQUE,
		phone            VARCHAR(20),
		preferences_json %s,
		date_of_birth    DATE,
		lifetime_spend   DECIMAL(15,2) DEFAULT 0.00,
		loyalty_points   BIGINT DEFAULT 0,
		is_premium       BOOLEAN DEFAULT FALSE,
		created_at       TIMESTAMP
	)`, jsonType))

	s.exec(t, `CREATE TABLE addresses (
		id          INT PRIMARY KEY,
		customer_id INT NOT NULL,
		label       VARCHAR(30),
		street      VARCHAR(255),
		city        VARCHAR(100),
		state       VARCHAR(100),
		country     CHAR(2) DEFAULT 'IN',
		zip_code    VARCHAR(20),
		is_default  BOOLEAN DEFAULT FALSE,
		FOREIGN KEY (customer_id) REFERENCES customers(id)
	)`)

	s.exec(t, `CREATE TABLE discount_codes (
		id           INT PRIMARY KEY,
		code         VARCHAR(30) UNIQUE,
		discount_pct TINYINT,
		max_uses     SMALLINT,
		used_count   SMALLINT DEFAULT 0,
		valid_from   DATE,
		valid_until  DATE,
		is_active    BOOLEAN DEFAULT TRUE
	)`)

	// discount_id is nullable — not every order uses a discount
	s.exec(t, `CREATE TABLE orders (
		id              INT PRIMARY KEY,
		customer_id     INT NOT NULL,
		address_id      INT NOT NULL,
		discount_id     INT DEFAULT NULL,
		order_date      TIMESTAMP,
		total_amount    DECIMAL(15,2),
		discount_amount DECIMAL(10,2) DEFAULT 0.00,
		currency        CHAR(3) DEFAULT 'INR',
		status          VARCHAR(50),
		notes           TEXT,
		is_gift         BOOLEAN DEFAULT FALSE,
		FOREIGN KEY (customer_id) REFERENCES customers(id),
		FOREIGN KEY (address_id)  REFERENCES addresses(id),
		FOREIGN KEY (discount_id) REFERENCES discount_codes(id)
	)`)

	s.exec(t, `CREATE TABLE order_items (
		id         INT PRIMARY KEY,
		order_id   INT NOT NULL,
		product_id INT NOT NULL,
		quantity   SMALLINT,
		unit_price DECIMAL(12,4),
		discount   DECIMAL(5,2) DEFAULT 0.00,
		line_total DECIMAL(15,4),
		FOREIGN KEY (order_id)   REFERENCES orders(id),
		FOREIGN KEY (product_id) REFERENCES products(id)
	)`)

	s.exec(t, `CREATE TABLE payments (
		id             INT PRIMARY KEY,
		order_id       INT NOT NULL,
		amount         DECIMAL(15,2),
		currency       CHAR(3) DEFAULT 'INR',
		method         VARCHAR(50),
		gateway_ref    VARCHAR(100),
		status         VARCHAR(30) DEFAULT 'SUCCESS',
		paid_at        TIMESTAMP,
		processing_fee DECIMAL(8,4) DEFAULT 0.0000,
		FOREIGN KEY (order_id) REFERENCES orders(id)
	)`)

	s.exec(t, `CREATE TABLE reviews (
		id            INT PRIMARY KEY,
		customer_id   INT NOT NULL,
		product_id    INT NOT NULL,
		rating        TINYINT,
		title         VARCHAR(150),
		comment       TEXT,
		helpful_votes SMALLINT DEFAULT 0,
		is_verified   BOOLEAN DEFAULT FALSE,
		submitted_at  TIMESTAMP,
		FOREIGN KEY (customer_id) REFERENCES customers(id),
		FOREIGN KEY (product_id)  REFERENCES products(id)
	)`)

	// actor_id -> customers; no FK on entity_id since it's polymorphic
	s.exec(t, fmt.Sprintf(`CREATE TABLE audit_logs (
		id          BIGINT PRIMARY KEY,
		entity_type VARCHAR(50),
		entity_id   INT,
		event_type  VARCHAR(50),
		actor_id    INT,
		old_state   %s,
		new_state   %s,
		ip_address  VARCHAR(45),
		user_agent  TEXT,
		created_at  TIMESTAMP,
		FOREIGN KEY (actor_id) REFERENCES customers(id)
	)`, jsonType, jsonType))
}

func (s *TreeSeeder) seedData(t testing.TB) {
	// Categories seeded manually to control self-referencing tree depth
	s.exec(t, `INSERT INTO categories VALUES 
		(1, NULL, 'Tech',        'tech',         0, TRUE),
		(2, 1,    'Mobile',      'mobile',        1, TRUE),
		(3, 2,    'Smartphones', 'smartphones',   2, TRUE)`)

	s.bulkInsert(t, "tags", 200, 3)
	s.bulkInsert(t, "brands", 500, 7)
	s.bulkInsert(t, "suppliers", 500, 8)
	s.bulkInsert(t, "warehouses", 20, 7)
	s.bulkInsert(t, "discount_codes", 1000, 8)

	s.bulkInsert(t, "products", 50000, 16)
	s.bulkInsert(t, "product_tags", 150000, 2)
	s.bulkInsert(t, "inventory", 100000, 6)
	s.bulkInsert(t, "customers", 50000, 11)
	s.bulkInsert(t, "addresses", 100000, 9)
	s.bulkInsert(t, "orders", 200000, 11)
	s.bulkInsert(t, "order_items", 500000, 7)
	s.bulkInsert(t, "payments", 200000, 9)
	s.bulkInsert(t, "reviews", 50000, 9)
	s.bulkInsert(t, "audit_logs", 100000, 10)
}

func (s *TreeSeeder) bulkInsert(t testing.TB, table string, total int, cols int) {
	batchSize := 500
	placeholder := "(" + strings.Repeat("?,", cols-1) + "?)"

	for i := 1; i <= total; i += batchSize {
		end := i + batchSize - 1
		if end > total {
			end = total
		}
		count := end - i + 1

		rows := make([]string, count)
		vals := make([]interface{}, 0, count*cols)
		for j := 0; j < count; j++ {
			rows[j] = placeholder
			vals = append(vals, s.genRow(table, i+j)...)
		}

		query := fmt.Sprintf("INSERT INTO %s VALUES %s", table, strings.Join(rows, ","))
		if s.scheme == "postgres" {
			query = s.rebind(query)
		}

		tx, err := s.db.Begin()
		require.NoError(t, err)
		_, err = tx.Exec(query, vals...)
		if err != nil {
			tx.Rollback()
			require.NoError(t, err, "failed at %s batch starting %d", table, i)
		}
		require.NoError(t, tx.Commit())

		if end%50000 == 0 || end == total {
			fmt.Printf("  -> Seeded %d/%d rows for table: %s\n", end, total, table)
		}
	}
}

var statuses = []string{"PENDING", "PROCESSING", "SHIPPED", "DELIVERED", "CANCELLED"}
var methods = []string{"UPI", "CARD", "NETBANKING", "WALLET", "COD"}
var stockStatuses = []string{"IN_STOCK", "LOW_STOCK", "OUT_OF_STOCK", "DISCONTINUED"}

func (s *TreeSeeder) genRow(table string, id int) []interface{} {
	now := time.Now()
	r := s.rng

	switch table {
	case "tags":
		return []interface{}{id, fmt.Sprintf("tag-%d", id), fmt.Sprintf("#%06X", r.Intn(0xFFFFFF))}
	case "brands":
		return []interface{}{id, fmt.Sprintf("Brand %d", id), `{"country":"India","tier":"A"}`, []byte{0xDE, 0xAD}, int16(1900 + r.Intn(124)), r.Float32() * 5, id%3 == 0}
	case "suppliers":
		return []interface{}{id, fmt.Sprintf("Supplier %d", id), `{"email":"sup@example.com","verified":true}`, fmt.Sprintf("ACC%07d", id), float64(r.Intn(500000)), "INR", now.AddDate(-r.Intn(10), 0, 0).Format("2006-01-02"), true}
	case "warehouses":
		return []interface{}{id, fmt.Sprintf("Warehouse %d", id), fmt.Sprintf("City-%d", id), 20.0 + r.Float64()*10, 77.0 + r.Float64()*10, r.Intn(100000), true}
	case "discount_codes":
		return []interface{}{id, fmt.Sprintf("DISC%06d", id), int8(r.Intn(50) + 1), int16(r.Intn(1000) + 10), int16(0), now.Format("2006-01-02"), now.AddDate(0, r.Intn(12)+1, 0).Format("2006-01-02"), true}
	case "products":
		return []interface{}{
			id, 3, (id % 500) + 1, (id % 500) + 1,
			fmt.Sprintf("Product %d", id), fmt.Sprintf("SKU-%06d", id),
			99.99 + float64(r.Intn(9000)), 50.00 + float64(r.Intn(4000)),
			r.Float32() * 5,
			"High-quality e-commerce product.",
			`{"color":"red","weight":"1.2kg","warranty":"1yr"}`,
			[]byte{0xDE, 0xAD, 0xBE, 0xEF},
			false, stockStatuses[r.Intn(len(stockStatuses))],
			now.AddDate(0, 0, -id%365).Format("2006-01-02"),
			now.Add(-time.Duration(id) * time.Hour),
		}
	case "product_tags":
		prodID := ((id - 1) / 3) + 1
		tagID := ((id-1)%3)*67 + 1
		return []interface{}{prodID, tagID}
	case "inventory":
		prodID := ((id - 1) % 50000) + 1
		warehouseID := ((id-1)/50000)%20 + 1
		return []interface{}{prodID, warehouseID, r.Intn(500), r.Intn(50), now, int16(r.Intn(20) + 5)}
	case "customers":
		return []interface{}{id, "User", fmt.Sprintf("%d", id), fmt.Sprintf("user%d@example.com", id), fmt.Sprintf("+91%010d", id), `{"theme":"dark","newsletter":true}`, now.AddDate(-25, 0, -id%30).Format("2006-01-02"), float64(r.Intn(100000)), int64(r.Intn(50000)), id%2 == 0, now.Add(-time.Duration(id) * time.Hour)}
	case "addresses":
		return []interface{}{id, (id % 50000) + 1, []string{"HOME", "WORK", "OTHER"}[r.Intn(3)], "123 Tech Lane", "Bhubaneswar", "Odisha", "IN", "751001", id%5 == 0}
	case "orders":
		// discount_id is nullable — only 20% of orders use a discount
		var discountID interface{}
		if id%5 == 0 {
			discountID = (id % 1000) + 1
		}
		return []interface{}{id, (id % 50000) + 1, (id % 100000) + 1, discountID, now.Add(-time.Duration(id) * time.Minute), 1500.00 + float64(r.Intn(10000)), float64(r.Intn(500)), "INR", statuses[r.Intn(len(statuses))], "Leave at door.", id%10 == 0}
	case "order_items":
		lineQty := int16(r.Intn(5) + 1)
		unitPrice := 1500.0 + float64(r.Intn(5000))
		return []interface{}{id, (id % 200000) + 1, (id % 50000) + 1, lineQty, unitPrice, float64(r.Intn(20)), float64(lineQty) * unitPrice}
	case "payments":
		return []interface{}{id, (id % 200000) + 1, 1500.00 + float64(r.Intn(9000)), "INR", methods[r.Intn(len(methods))], fmt.Sprintf("TXN-%010d", id), "SUCCESS", now.Add(-time.Duration(id) * time.Minute), r.Float64() * 30}
	case "reviews":
		return []interface{}{id, (id % 50000) + 1, (id % 50000) + 1, int8(r.Intn(5) + 1), fmt.Sprintf("Review title %d", id), "Excellent product, highly recommended!", int16(r.Intn(100)), id%3 == 0, now.Add(-time.Duration(id) * time.Hour)}
	case "audit_logs":
		events := []string{"LOGIN", "LOGOUT", "ORDER_PLACED", "PAYMENT_DONE", "REVIEW_ADDED", "PROFILE_UPDATE"}
		return []interface{}{id, "USER", (id % 50000) + 1, events[r.Intn(len(events))], (id % 50000) + 1, `{"before":null}`, `{"after":"updated"}`, fmt.Sprintf("192.168.%d.%d", r.Intn(255), r.Intn(255)), "Mozilla/5.0 (Android)", now.Add(-time.Duration(id) * time.Minute)}
	default:
		return []interface{}{id, "dummy", 1}
	}
}

func (s *TreeSeeder) rebind(query string) string {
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

func (s *TreeSeeder) exec(t testing.TB, query string) {
	_, err := s.db.Exec(query)
	require.NoError(t, err)
}

func TestTreeSeeder(t *testing.T) {
	dsn := "user:password@tcp(localhost:3306)/dest_db?parseTime=true"
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	defer db.Close()

	db.SetMaxOpenConns(50)
	db.SetMaxIdleConns(50)

	seeder := NewTreeSeeder(db, "mysql")
	fmt.Println("🚀 Starting Tree Seeder (~1.45M rows)...")
	start := time.Now()
	seeder.Setup(t)
	fmt.Printf("✅ Seeding complete in %v\n", time.Since(start))
}
