docker exec -i synq-postgres psql -U user -d source_db <<EOF
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS locations;
DROP TABLE IF EXISTS countries;
DROP TABLE IF EXISTS regions;

CREATE TABLE regions (region_id SERIAL PRIMARY KEY, name VARCHAR(25));
CREATE TABLE countries (country_id CHAR(2) PRIMARY KEY, name VARCHAR(40), region_id INTEGER REFERENCES regions(region_id));
CREATE TABLE locations (location_id SERIAL PRIMARY KEY, address VARCHAR(40), country_id CHAR(2) REFERENCES countries(country_id));
CREATE TABLE departments (dept_id SERIAL PRIMARY KEY, name VARCHAR(30), location_id INTEGER REFERENCES locations(location_id));
CREATE TABLE employees (emp_id SERIAL PRIMARY KEY, name VARCHAR(25), dept_id INTEGER REFERENCES departments(dept_id));

INSERT INTO regions (name) VALUES ('Americas');
INSERT INTO countries (country_id, name, region_id) VALUES ('US', 'United States', 1);
INSERT INTO locations (address, country_id) VALUES ('123 Main St', 'US');
INSERT INTO departments (name, location_id) VALUES ('Engineering', 1);
INSERT INTO employees (name, dept_id) VALUES ('John Doe', 1);
EOF


docker exec -i synq-mysql mysql -u user -ppassword dest_db <<EOF
SET FOREIGN_KEY_CHECKS=0;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS locations;
DROP TABLE IF EXISTS countries;
DROP TABLE IF EXISTS regions;
SET FOREIGN_KEY_CHECKS=1;

CREATE TABLE regions (region_id INT PRIMARY KEY, name VARCHAR(25));
CREATE TABLE countries (country_id CHAR(2) PRIMARY KEY, name VARCHAR(40), region_id INT, FOREIGN KEY (region_id) REFERENCES regions(region_id));
CREATE TABLE locations (location_id INT PRIMARY KEY, address VARCHAR(40), country_id CHAR(2), FOREIGN KEY (country_id) REFERENCES countries(country_id));
CREATE TABLE departments (dept_id INT PRIMARY KEY, name VARCHAR(30), location_id INT, FOREIGN KEY (location_id) REFERENCES locations(location_id));
CREATE TABLE employees (emp_id INT PRIMARY KEY, name VARCHAR(25), dept_id INT, FOREIGN KEY (dept_id) REFERENCES departments(dept_id));
EOF