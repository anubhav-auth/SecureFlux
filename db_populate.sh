#!/bin/bash

# 1. Clean up local artifacts from previous runs
echo "Cleaning up local artifacts..."
rm -f failures.jsonl migration_report.json

# 2. Reset Postgres (Source)
# We insert a "poison row" (duplicate email) to test Phase 4 Failure Isolation.
echo "Resetting Source Database (Postgres)..."
docker exec -i synq-postgres psql -U user -d source_db <<EOF
-- Clean DBs: Drop child tables first to avoid FK conflicts
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS customers;

CREATE TABLE customers (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255),
    email VARCHAR(255) -- No UNIQUE constraint here, allows duplicate
);

CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    customer_id INTEGER REFERENCES customers(id),
    total NUMERIC(10,2),
    created_at TIMESTAMP DEFAULT NOW()
);

-- Seed Data
INSERT INTO customers (name, email) VALUES 
('Alice', 'alice@example.com'),
('Bob', 'bob@example.com'),
('Charlie', 'charlie@example.com'),
('Poison Ivy', 'alice@example.com'); -- Duplicate email (Poison Row)

INSERT INTO orders (customer_id, total) VALUES 
(1, 100.50),
(1, 200.00),
(2, 50.00),
(3, 300.00),
(4, 999.99); -- Order for the poison customer (will also fail in dest)
EOF

# 3. Reset MySQL (Destination)
# We add a UNIQUE constraint to 'email' to force the conflict.
echo "Resetting Destination Database (MySQL)..."
docker exec -i synq-mysql mysql -u user -ppassword dest_db <<EOF
SET FOREIGN_KEY_CHECKS=0;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS customers;
SET FOREIGN_KEY_CHECKS=1;

CREATE TABLE customers (
    id INT PRIMARY KEY,
    name VARCHAR(255),
    email VARCHAR(255),
    UNIQUE(email) -- Constraint to trigger failure for 'Poison Ivy'
);

CREATE TABLE orders (
    id INT PRIMARY KEY,
    customer_id INT,
    total DECIMAL(10,2),
    created_at DATETIME,
    FOREIGN KEY (customer_id) REFERENCES customers(id)
);
EOF

echo "Databases populated successfully."