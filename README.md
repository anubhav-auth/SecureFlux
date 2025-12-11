Synq: High-Performance Database Migration Tool
==============================================

**Synq** is a blazing-fast, single-binary database migration tool engineered for zero-downtime workflows. Written in Go, it streams data from PostgreSQL to MySQL with automatic dependency resolution, resilient failure handling, and zero intermediate disk usage.

> **Performance:** Benchmarked at **>48,000 rows/second** on standard hardware (MacBook Air M2).

🚀 Why Synq?
------------

Traditional tools like `pg_dump` or `mysqldump` rely on slow, disk-heavy intermediate files and often fail completely on a single error. Synq is different:

-   **Streaming Pipeline:** Data flows through fixed-size memory buffers. No files = no I/O bottlenecks.

-   **Intelligent Ordering:** Automatically resolves Foreign Key dependencies (Topological Sort) to prevent constraint violations.

-   **Resilient:** A "Dead Letter Queue" (DLQ) captures failed rows without stopping the migration. 99.9% of your data arrives even if 0.1% is bad.

-   **Transformations:** Apply rules like `lowercase`, `drop`, or `mask` in-flight.

-   **Zero Dependencies:** A single, statically compiled binary that runs anywhere.

📦 Installation
---------------

Download the latest release for your platform. No dependencies required.

### Linux / macOS

```
# Download (Adjust version as needed)
curl -L -o synq [https://github.com/anubhav-auth/synq/releases/download/v1.0.0/synq-linux-amd64](https://github.com/anubhav-auth/synq/releases/download/v1.0.0/synq-linux-amd64)

# Make executable
chmod +x synq

# Run
./synq version

```

### Windows (PowerShell)

```
Invoke-WebRequest -Uri [https://github.com/anubhav-auth/synq/releases/download/v1.0.0/synq-windows-amd64.exe](https://github.com/anubhav-auth/synq/releases/download/v1.0.0/synq-windows-amd64.exe) -OutFile synq.exe
.\synq.exe version

```

⚡ Quick Start
-------------

### 1\. Configure

Create a `config.yaml` file to define your source, destination, and tuning parameters.

```
source: "postgres://user:password@localhost:5432/src_db?sslmode=disable"
dest: "user:password@tcp(localhost:3306)/dest_db"

batch_size: 5000
workers: 4
error_threshold: 0.05 # Abort if >5% of rows fail

# Optional: Capture failed rows here
dlq_path: "failures.jsonl"

```

### 2\. Run

Execute the migration. Synq will handle the rest.

```
./synq migrate --config config.yaml

```

**Output:**

```
INFO  Starting Synq Migration dest=[REDACTED] source=[REDACTED]
INFO  Introspecting schema...
INFO  Resolved migration order order=["users","orders","payments"]
INFO  Starting table migration table=users
INFO  progress elapsed=1.0s rate=42500.0 rows=42500 table=users
INFO  Table migration completed failed=0 table=users written=100000
...
INFO  Full migration successful
INFO  Summary report generated path=migration_report.json

```

🛠️ Advanced Configuration
--------------------------

Synq supports powerful in-flight transformations. Map columns, mask PII, or drop legacy fields without writing SQL scripts.

```
mappings:
  - table: "customers"
    transformations:
      - column: "email"
        action: "lowercase"       # Normalize emails
      - column: "legacy_id"
        action: "drop"            # Remove unused columns
      - column: "status"
        action: "default"         # Fill NULLs
        params:
          value: "active"
      - column: "ssn"
        action: "mask"            # Redact sensitive data (Coming in v1.1)

```

📊 Observability
----------------

Synq is designed for transparency.

1.  **Real-time Console Output:** Live throughput (rows/sec) and ETA.

2.  **JSON Summary Report:** A machine-readable report (`migration_report.json`) generated at the end of every run.

3.  **Dead Letter Queue (DLQ):** Failed rows are saved to a JSONL file (`failures.jsonl`) with the error reason, allowing for manual inspection and retry.

**Example Report:**

```
{
  "status": "completed",
  "duration_seconds": 2.05,
  "totals": {
    "rows_read": 100000,
    "rows_written": 100000,
    "rows_failed": 0
  }
}

```

👨‍💻 Development
-----------------

Want to contribute?

**Prerequisites:**

-   Go 1.21+

-   Docker & Docker Compose (for integration tests)

**Commands:**

```
# Run Unit Tests
make test-unit

# Run Integration Tests (spins up Postgres & MySQL containers)
make up
make test-integration

# Build Binary
make build

```

📜 License
----------

This project is licensed under the MIT