#!/bin/bash
# Generate 100,000 Users for benchmark
# Requirement: NFR-P01

echo "Seeding 100,000 rows for benchmark..."

docker exec -i synq-postgres psql -U user -d source_db <<EOF
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
GRANT ALL ON SCHEMA public TO "user";
GRANT ALL ON SCHEMA public TO public;

CREATE TABLE customers (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255),
    email VARCHAR(255)
);

INSERT INTO customers (name, email)
SELECT 'Bench User ' || i, 'bench' || i || '@speed.com'
FROM generate_series(1, 100000) AS i;
EOF

echo "Resetting MySQL destination..."
docker exec -i synq-mysql mysql -u user -ppassword <<EOF
DROP DATABASE IF EXISTS dest_db;
CREATE DATABASE dest_db;
USE dest_db;
CREATE TABLE customers (
    id INT PRIMARY KEY,
    name VARCHAR(255),
    email VARCHAR(255)
);
EOF