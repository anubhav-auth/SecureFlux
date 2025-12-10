#!/bin/bash

# 1. Clean up local artifacts from previous runs
echo "Cleaning up local artifacts..."
rm -f failures.jsonl migration_report.json

# 2. Reset Postgres (Source) - THE NUCLEAR OPTION
echo "Resetting Source Database (Postgres)..."
docker exec -i synq-postgres psql -U user -d source_db <<EOF
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
-- "user" is a reserved keyword, must be quoted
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
(4, 999.99); 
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
    UNIQUE(email)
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