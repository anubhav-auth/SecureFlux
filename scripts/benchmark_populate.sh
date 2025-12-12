#!/bin/bash
# BENCHMARK V8: Parallel "Loud" Mode
# - Strategy: Drop Constraints -> Parallel Load -> Restore Constraints
# - Change: Enabled stdout/stderr for all 20 workers so you can see progress bars.
# - Note: Output will be interleaved (mixed) because processes run simultaneously.

echo "Starting V8 Parallel Stress Test (Loud Mode)..."

# -----------------------------------------------------------------------------
# 1. SETUP: Schema & Helper Function
# -----------------------------------------------------------------------------
echo "1. Initializing Schema (No Foreign Keys)..."
docker exec -i synq-postgres psql -U user -d source_db <<EOF
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
GRANT ALL ON SCHEMA public TO "user";
GRANT ALL ON SCHEMA public TO public;

-- Function definition with logging enabled
CREATE OR REPLACE FUNCTION populate_table(t_idx INT) RETURNS VOID AS \$\$
DECLARE
    -- Config
    total_rows INT := 1000000;
    chunk_size INT := 50000;
    chunks     INT := 20;
    
    -- Loop vars
    chunk_idx  INT;
    start_row  INT;
    end_row    INT;
    
    -- Dynamic SQL vars
    col_count INT;
    col_type INT;
    col_def TEXT;
    col_list TEXT;
    val_list TEXT;
    has_pii BOOLEAN;
BEGIN
    -- A. Generate Table Schema
    col_count := (t_idx * 7 % 40) + 10; 
    col_def := '';
    col_list := '';
    
    FOR j IN 1..col_count LOOP
        col_type := (j % 4);
        col_list := col_list || ', col_' || j;
        IF col_type = 0 THEN col_def := col_def || ', col_' || j || ' INTEGER';
        ELSIF col_type = 1 THEN col_def := col_def || ', col_' || j || ' BOOLEAN';
        ELSIF col_type = 2 THEN col_def := col_def || ', col_' || j || ' NUMERIC(10,2)';
        ELSE col_def := col_def || ', col_' || j || ' TEXT';
        END IF;
    END LOOP;

    has_pii := (t_idx % 3 = 0);
    IF has_pii THEN
        col_def := col_def || ', email TEXT, ssn TEXT, credit_card TEXT';
        col_list := col_list || ', email, ssn, credit_card';
    END IF;

    -- B. Create Table (No FKs yet)
    EXECUTE format('
        CREATE TABLE IF NOT EXISTS table%s (
            id SERIAL PRIMARY KEY,
            parent_id INTEGER NOT NULL,
            uuid_ref UUID DEFAULT gen_random_uuid(),
            created_at TIMESTAMP DEFAULT NOW()' || col_def || '
        )', t_idx);

    -- C. Build Value List
    val_list := '';
    FOR j IN 1..col_count LOOP
        col_type := (j % 4);
        IF col_type = 0 THEN val_list := val_list || ', ' || (j * 100) || ' + g';
        ELSIF col_type = 1 THEN val_list := val_list || ', (g %% 2 = 0)';
        ELSIF col_type = 2 THEN val_list := val_list || ', (g * 0.5)';
        ELSE val_list := val_list || ', md5(g::text)';
        END IF;
    END LOOP;

    IF has_pii THEN
        val_list := val_list || 
            ', ''user_'' || ' || t_idx || ' || ''_'' || g || ''@test.com''' ||
            ', ''000-'' || (10 + (g %% 89)) || ''-'' || (1000 + (g %% 8999))' || 
            ', (1000000000000000 + g)::text'; 
    END IF;

    -- D. Chunked Insert with Progress Logging
    FOR chunk_idx IN 1..chunks LOOP
        start_row := ((chunk_idx - 1) * chunk_size) + 1;
        end_row   := (chunk_idx * chunk_size);

        EXECUTE format('
            INSERT INTO table%s (parent_id, created_at' || col_list || ') 
            SELECT 
                CASE WHEN g <= %s THEN g ELSE (g %% %s) + 1 END,
                NOW()' || val_list || ' 
            FROM generate_series(%s, %s) AS g', 
            t_idx, total_rows, total_rows, start_row, end_row);
            
        -- LOGGING: This will appear in your terminal now
        RAISE NOTICE 'Worker %: Processed % / % rows', t_idx, end_row, total_rows;
    END LOOP;
    
    -- E. Poison Rows
    IF has_pii THEN
        EXECUTE format('
            INSERT INTO table%s (parent_id, created_at, email, ssn, credit_card)
            VALUES (1, NOW(), ''duplicate_poison@test.com'', ''000-00-0000'', ''0000'')', t_idx);
    END IF;
END \$\$ LANGUAGE plpgsql;
EOF

# -----------------------------------------------------------------------------
# 2. PARALLEL POPULATION
# -----------------------------------------------------------------------------
echo "2. Launching 20 Parallel Workers (Output enabled)..."
pids=""

for i in {1..20}; do
    (
        # We removed "> /dev/null" so you can see the RAISE NOTICE output
        docker exec synq-postgres psql -U user -d source_db -c "SELECT populate_table($i);"
    ) &
    
    pids="$pids $!"
done

echo "   ... All workers launched. You should see interleaved progress logs below."
wait $pids
echo "   ... Data population complete."

# -----------------------------------------------------------------------------
# 3. ADD CONSTRAINTS (Post-Load)
# -----------------------------------------------------------------------------
echo "3. Applying Foreign Key Constraints..."
docker exec -i synq-postgres psql -U user -d source_db <<EOF
DO \$\$
DECLARE
    i INT;
BEGIN
    FOR i IN 2..20 LOOP
        RAISE NOTICE 'Linking table% to table%...', i, i-1;
        EXECUTE format('
            ALTER TABLE table%s 
            ADD CONSTRAINT fk_parent_%s 
            FOREIGN KEY (parent_id) REFERENCES table%s(id)', i, i, i-1);
    END LOOP;
END \$\$ LANGUAGE plpgsql;
EOF

echo "Postgres Source Ready."

# -----------------------------------------------------------------------------
# 4. RESET DESTINATION (MySQL)
# -----------------------------------------------------------------------------
echo "4. Resetting MySQL destination..."

rm -f mysql_v8_schema.sql
touch mysql_v8_schema.sql

cat >> mysql_v8_schema.sql <<SQL_EOF
DROP DATABASE IF EXISTS dest_db;
CREATE DATABASE dest_db;
USE dest_db;
SET FOREIGN_KEY_CHECKS=0;
SQL_EOF

for i in {1..20}; do
    col_count=$(( (i * 7 % 40) + 10 ))
    col_defs=""
    for ((j=1; j<=col_count; j++)); do
        col_type=$((j % 4))
        if [ "$col_type" -eq 0 ]; then col_defs="${col_defs}, col_${j} INT";
        elif [ "$col_type" -eq 1 ]; then col_defs="${col_defs}, col_${j} TINYINT(1)";
        elif [ "$col_type" -eq 2 ]; then col_defs="${col_defs}, col_${j} DECIMAL(10,2)";
        else col_defs="${col_defs}, col_${j} TEXT";
        fi
    done

    has_pii=$(( i % 3 == 0 ))
    pii_defs=""
    constraints=""
    if [ "$has_pii" -eq 1 ]; then
        pii_defs=", email VARCHAR(255), ssn TEXT, credit_card TEXT"
        constraints=", CONSTRAINT unique_email_$i UNIQUE (email)"
    fi

    if [ "$i" -eq 1 ]; then
        echo "CREATE TABLE table1 (id INT PRIMARY KEY AUTO_INCREMENT, parent_id INT NOT NULL, uuid_ref CHAR(36), created_at DATETIME ${col_defs} ${pii_defs} ${constraints});" >> mysql_v8_schema.sql
    else
        prev=$((i-1))
        # CORRECTED LINE BELOW: Added uuid_ref CHAR(36)
        echo "CREATE TABLE table$i (id INT PRIMARY KEY AUTO_INCREMENT, parent_id INT NOT NULL, uuid_ref CHAR(36), created_at DATETIME ${col_defs} ${pii_defs} ${constraints}, FOREIGN KEY (parent_id) REFERENCES table$prev(id));" >> mysql_v8_schema.sql
    fi
done

cat >> mysql_v8_schema.sql <<SQL_EOF
SET FOREIGN_KEY_CHECKS=1;
SQL_EOF

echo "Applying MySQL V8 schema..."
docker exec -i synq-mysql mysql -u user -ppassword < mysql_v8_schema.sql > /dev/null 2>&1
rm mysql_v8_schema.sql

echo "Benchmark V8 Setup Complete. Ready for Synq."