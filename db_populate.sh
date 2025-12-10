#!/bin/bash

# 1. Clean up local artifacts from previous runs
echo "Cleaning up local artifacts..."
rm -f failures.jsonl migration_report.json

# 2. Reset Postgres (Source) - THE NUCLEAR OPTION
echo "Resetting Source Database (Postgres)..."
docker exec -i synq-postgres psql -U user -d source_db <<EOF
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
GRANT ALL ON SCHEMA public TO "user";
GRANT ALL ON SCHEMA public TO public;

-- Create Schema
CREATE TABLE customers (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255),
    email VARCHAR(255)
);

CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    customer_id INTEGER REFERENCES customers(id),
    total NUMERIC(10,2),
    created_at TIMESTAMP DEFAULT NOW()
);

-- Seed Data: 210 Rows Total
-- 1. Insert 200 Valid Users (user1...user200)
INSERT INTO customers (name, email)
SELECT 'User ' || i, 'user' || i || '@example.com'
FROM generate_series(1, 200) AS i;

-- 2. Insert 10 "Poison" Users (Duplicates of user1...user10)
-- These will FAIL in MySQL due to UNIQUE(email)
INSERT INTO customers (name, email)
SELECT 'Poison ' || i, 'user' || i || '@example.com'
FROM generate_series(1, 10) AS i;

-- 3. Insert Orders (Just some valid data)
INSERT INTO orders (customer_id, total)
SELECT i, 100.00
FROM generate_series(1, 50) AS i;
EOF

# 3. Reset MySQL (Destination)
echo "Resetting Destination Database (MySQL)..."
docker exec -i synq-mysql mysql -u user -ppassword <<EOF
DROP DATABASE IF EXISTS dest_db;
CREATE DATABASE dest_db;
USE dest_db;

CREATE TABLE customers (
    id INT PRIMARY KEY,
    name VARCHAR(255),
    email VARCHAR(255),
    UNIQUE(email) -- The Constraint that triggers the failure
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