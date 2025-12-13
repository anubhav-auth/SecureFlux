#!/bin/bash
echo "Resetting MySQL destination ONLY..."

# 1. Generate Schema File
rm -f mysql_reset.sql
cat >> mysql_reset.sql <<SQL
DROP DATABASE IF EXISTS dest_db;
CREATE DATABASE dest_db;
USE dest_db;
SET FOREIGN_KEY_CHECKS=0;
SQL

# 2. Loop to Generate Table Definitions (with uuid_ref fix)
for i in {1..20}; do
    # Calculate column count to match source logic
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

    # PII columns logic
    has_pii=$(( i % 3 == 0 ))
    pii_defs=""
    constraints=""
    if [ "$has_pii" -eq 1 ]; then
        pii_defs=", email VARCHAR(255), ssn TEXT, credit_card TEXT"
        constraints=", CONSTRAINT unique_email_$i UNIQUE (email)"
    fi

    # Create Table Statement
    if [ "$i" -eq 1 ]; then
        echo "CREATE TABLE table1 (id INT PRIMARY KEY AUTO_INCREMENT, parent_id INT NOT NULL, uuid_ref CHAR(36), created_at DATETIME ${col_defs} ${pii_defs} ${constraints});" >> mysql_reset.sql
    else
        prev=$((i-1))
        echo "CREATE TABLE table$i (id INT PRIMARY KEY AUTO_INCREMENT, parent_id INT NOT NULL, uuid_ref CHAR(36), created_at DATETIME ${col_defs} ${pii_defs} ${constraints}, FOREIGN KEY (parent_id) REFERENCES table$prev(id));" >> mysql_reset.sql
    fi
done

cat >> mysql_reset.sql <<SQL
SET FOREIGN_KEY_CHECKS=1;
SQL

# 3. Apply Schema
docker exec -i synq-mysql mysql -u user -ppassword < mysql_reset.sql > /dev/null 2>&1
rm mysql_reset.sql

echo "MySQL Destination has been reset (Source Postgres untouched)."
