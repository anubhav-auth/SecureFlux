docker exec -i synq-postgres psql -U user -d source_db <<EOF
-- 1. Clean up potential leftovers
DROP TABLE IF EXISTS chicken CASCADE;
DROP TABLE IF EXISTS egg CASCADE;

-- 2. Create tables (Define one FK immediately)
CREATE TABLE chicken (id SERIAL PRIMARY KEY, egg_id INTEGER);
CREATE TABLE egg (id SERIAL PRIMARY KEY, chicken_id INTEGER REFERENCES chicken(id));

-- 3. Add the second FK to close the loop (Cycle created!)
ALTER TABLE chicken ADD CONSTRAINT fk_egg FOREIGN KEY (egg_id) REFERENCES egg(id);
EOF