# Resiliency Test Suite

This directory contains **Chaos Engineering** and **Resiliency** tests for Synq. Unlike standard integration tests that verify "happy paths," these tests intentionally inject failures—network partitions, data corruption, constraint violations, and forced shutdowns—to validate the system's robustness.

## 🧪 Test Philosophy: The "N×N Mesh"

All tests in this suite run against a **Full Mesh** of supported adapters. Every test creates a matrix of permutations (e.g., Postgres → MySQL, MongoDB → SQLite, etc.) to ensure consistent behavior across all source/destination combinations.

| Adapter | Role | Verified In |
|---------|------|-------------|
| **PostgreSQL** | Source & Dest | ✅ All Tests |
| **MySQL** | Source & Dest | ✅ All Tests |
| **MongoDB** | Source & Dest | ✅ All Tests |
| **SQLite** | Source & Dest | ✅ All Tests |

## 📂 Test Scenarios

### 1. Partial Failure (`poison_row_test.go`)
**Scenario:** A batch contains 10 rows, but one of them is "poison" (e.g., a Duplicate Key collision).
- **Goal:** Verify **Failure Isolation**.
- **Expectation:**
  - The batch fails initially.
  - The system falls back to row-by-row processing.
  - **9 Valid Rows** are successfully migrated.
  - **1 Poison Row** is captured in the Dead Letter Queue (DLQ).
  - The process exits with success (0), not a crash.

### 2. Atomicity & Rollback (`transaction_rollback_test.go`)
**Scenario:** A batch contains a row that violates a schema constraint (e.g., `VARCHAR(5)` limit or MongoDB Schema Validation) mid-way through the batch.
- **Goal:** Verify **Transactional Integrity**.
- **Expectation:**
  - The entire batch is rolled back (no partial writes).
  - The system retries valid rows individually.
  - **Result:** The destination database contains *only* the valid data, with no corruption or duplication.

### 3. Network/Disk Failure (`network_interrupt_test.go`)
**Scenario:** The destination database becomes unavailable mid-migration.
- **Simulation:**
  - **Docker Containers:** Uses `docker pause` / `docker unpause` to simulate a network partition.
  - **SQLite:** Renames the `.db` file to simulate a disk failure/unplug event.
- **Goal:** Verify **Graceful Recovery**.
- **Expectation:**
  - The system does not hang indefinitely.
  - It either retries and recovers (if duration is short) OR exits gracefully with a clear error message.
  - No data corruption occurs.

### 4. Graceful Shutdown (`sigterm_test.go`)
**Scenario:** The migration process receives a `SIGTERM` signal (e.g., during a Kubernetes deployment shutdown or `Ctrl+C`).
- **Goal:** Verify **Controlled Termination**.
- **Expectation:**
  - The application catches the `SIGTERM` signal using context cancellation.
  - It stops accepting new batches but finishes any *in-flight* database operations and resource cleanup.
  - The process exits cleanly (status code 0 or handled status 1), indicating a controlled stop rather than a hard crash.

## 🚀 Running the Tests

### Prerequisites
* **Docker & Docker Compose**: Required for Postgres, MySQL, and MongoDB.
* **Go 1.21+**

### Quick Start
1.  **Start the Environment**
    ```bash
    make up
    # or
    docker-compose up -d
    ```

2.  **Run All Resiliency Tests**
    ```bash
    go test -v ./tests/resiliency
    ```

3.  **Run Specific Scenarios**
    ```bash
    # Test only the graceful shutdown logic
    go test -v ./tests/resiliency -run TestGracefulShutdown
    
    # Test a specific path (e.g., Postgres -> MongoDB)
    go test -v ./tests/resiliency -run TestPoisonRowMatrix/postgres_to_mongodb
    ```

## 🛠️ Debugging

* **Logs:** Tests output structured logs (`INFO`, `ERROR`) to stdout. Use `go test -v` to see them.
* **Artifacts:** Failed rows (DLQ) and reports are generated in the `./test_data/` directory.
    * `./test_data/poison_postgres_mysql.jsonl`
    * `./test_data/report.json`
* **Cleanup:** The `./test_data` folder is cleaned up and recreated automatically at the start of the suite.