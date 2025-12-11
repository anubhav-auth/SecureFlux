#!/bin/bash
# Generate 1 Million rows across 20 tables with dependencies and varying columns
# Requirement: NFR-P01 (Enhanced)

echo "Seeding 1M rows across 20 tables for benchmark..."

# 1. Populate Postgres Source
# We use a PL/pgSQL block to efficiently generate tables and data server-side.
# We add RAISE NOTICE to print progress to the console.
docker exec -i synq-postgres psql -U user -d source_db <<EOF
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
GRANT ALL ON SCHEMA public TO "user";
GRANT ALL ON SCHEMA public TO public;

DO \$\$
DECLARE
    i INT;
    j INT;
    rows_per_table INT := 50000;
    extra_cols INT;
    col_def TEXT;
    col_list TEXT;
    val_list TEXT;
BEGIN
    -- 1. Create Tables
    RAISE NOTICE 'Creating tables...';
    
    -- Table 1 Creation
    extra_cols := (1 % 5) + 1;
    col_def := '';
    FOR j IN 1..extra_cols LOOP
        col_def := col_def || ', col_' || j || ' TEXT';
    END LOOP;
    
    EXECUTE 'CREATE TABLE table1 (
        id SERIAL PRIMARY KEY,
        created_at TIMESTAMP DEFAULT NOW()' || col_def || '
    )';

    -- Tables 2-20 Creation (with FKs)
    FOR i IN 2..20 LOOP
        extra_cols := (i % 5) + 1;
        col_def := '';
        FOR j IN 1..extra_cols LOOP
            col_def := col_def || ', col_' || j || ' TEXT';
        END LOOP;

        EXECUTE format('
            CREATE TABLE table%s (
                id SERIAL PRIMARY KEY,
                parent_id INTEGER NOT NULL REFERENCES table%s(id),
                created_at TIMESTAMP DEFAULT NOW()' || col_def || '
            )', i, i-1);
    END LOOP;

    -- 2. Insert Data
    RAISE NOTICE 'Starting data insertion...';
    
    -- Table 1 Insertion
    RAISE NOTICE 'Populating table1...';
    extra_cols := (1 % 5) + 1;
    col_list := '';
    val_list := '';
    FOR j IN 1..extra_cols LOOP
        col_list := col_list || ', col_' || j;
        val_list := val_list || ', ''data_1_' || j || '_'' || g';
    END LOOP;
    
    EXECUTE 'INSERT INTO table1 (created_at' || col_list || ') 
             SELECT NOW()' || val_list || ' FROM generate_series(1, ' || rows_per_table || ') AS g';

    -- Tables 2-20 Insertion
    FOR i IN 2..20 LOOP
        RAISE NOTICE 'Populating table%...', i;
        extra_cols := (i % 5) + 1;
        col_list := '';
        val_list := '';
        FOR j IN 1..extra_cols LOOP
            col_list := col_list || ', col_' || j;
            val_list := val_list || ', ''data_' || i || '_' || j || '_'' || g';
        END LOOP;

        EXECUTE format('
            INSERT INTO table%s (parent_id, created_at' || col_list || ') 
            SELECT g, NOW()' || val_list || ' 
            FROM generate_series(1, %s) AS g', i, rows_per_table);
    END LOOP;
END \$\$;
EOF

echo "Postgres population complete."

# 2. Reset MySQL Destination
echo "Resetting MySQL destination..."

# Generate MySQL schema file dynamically
rm -f mysql_schema.sql
touch mysql_schema.sql

cat >> mysql_schema.sql <<SQL_EOF
DROP DATABASE IF EXISTS dest_db;
CREATE DATABASE dest_db;
USE dest_db;
SQL_EOF

echo "Generating MySQL schema for 20 tables..."
# Loop to generate CREATE TABLE statements for MySQL
for i in {1..20}; do
    extra_cols=$(( (i % 5) + 1 ))
    
    # Build extra column definitions
    col_defs=""
    for ((j=1; j<=extra_cols; j++)); do
        col_defs="${col_defs}, col_${j} TEXT"
    done

    if [ "$i" -eq 1 ]; then
        echo "CREATE TABLE table1 (
            id INT PRIMARY KEY,
            created_at DATETIME${col_defs}
        );" >> mysql_schema.sql
    else
        prev=$((i-1))
        echo "CREATE TABLE table$i (
            id INT PRIMARY KEY,
            parent_id INT NOT NULL,
            created_at DATETIME${col_defs},
            FOREIGN KEY (parent_id) REFERENCES table$prev(id)
        );" >> mysql_schema.sql
    fi
done

# Execute the generated SQL against the MySQL container
echo "Applying MySQL schema..."
docker exec -i synq-mysql mysql -u user -ppassword < mysql_schema.sql
rm mysql_schema.sql

echo "MySQL schema reset complete."