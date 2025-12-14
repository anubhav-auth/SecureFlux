Synq Integration Test Suite
===========================

This directory contains end-to-end integration tests that validate the core functionality of Synq v2. Unlike unit tests, these tests operate against real, running database instances managed via Docker Compose.

🧪 Test Scope
-------------

The suite performs a **Full Mesh Matrix Validation** (N×N), ensuring every supported source can migrate data to every supported destination.

| Source \ Dest | PostgreSQL | MySQL | SQLite | MongoDB |
|---------------|------------|-------|--------|----------|
| **PostgreSQL** | N/A        | ✅    | ✅     | ✅       |
| **MySQL**      | ✅         | N/A   | ✅     | ✅       |
| **SQLite**     | ✅         | ✅    | N/A    | ✅       |
| **MongoDB**    | ✅         | ✅    | ✅     | N/A      |


### Key Features Verified

-   **Universal Data Fidelity:** Ensures complex types (JSON, BSON, Binary, Time, Boolean) are preserved across heterogeneous systems with varying type definitions.

-   **Adapter Decoupling:** Verifies that the internal `GenericRecord` format correctly bridges different drivers without direct coupling.

-   **Schema Adaptation:** Validates dynamic schema handling (e.g., automatically dropping MongoDB `_id` field when writing to strict SQL schemas).

-   **CLI Entrypoints:** Ensures the built binary correctly parses flags, loads plugins, and executes commands (`version`, `adapters`, `validate`).

🚀 Running the Tests
--------------------

### Prerequisites

-   **Docker & Docker Compose**: Required to spin up the database containers.

-   **Go 1.21+**: Required to run the test suite.

### Quick Start

Use the Makefile in the project root for the streamlined workflow:

```
# 1. Start the test environment (Postgres, MySQL, Mongo)
make up

# 2. Run the integration suite
make test-integration

# 3. Cleanup (Stop containers)
make down

```

### Manual Execution

If you want to run specific tests or debug a single migration path:

```
# Run only the Full Mesh Matrix test
go test -v ./tests/integration -run TestFullMeshMigration

# Run a specific path (e.g., Postgres -> MongoDB)
go test -v ./tests/integration -run TestFullMeshMigration/postgres_to_mongodb

```

📂 Test Components
------------------

-   **`e2e_matrix_test.go`**: The core test harness. It iterates through all adapter combinations, seeds the source with a rich dataset (containing all supported data types), executes the migration via the Orchestrator, and verifies the destination data integrity.

-   **`cli_entrypoint_test.go`**: Compiles the binary on the fly and tests CLI commands (`version`, `adapters`, `validate`) to ensure the user interface works as expected.

-   **`seeder.go`**: A database-agnostic seeding utility that handles DDL creation and data insertion for all supported dialects (PostgreSQL, MySQL, SQLite, MongoDB).

🛠️ Environment Details
-----------------------

The test environment matches the `docker-compose.yml` configuration:

-   **PostgreSQL:** Port `5432` (User: `user`, Pass: `password`, DB: `source_db`)

-   **MySQL:** Port `3306` (User: `user`, Pass: `password`, DB: `dest_db`)

-   **MongoDB:** Port `27017` (User: `user`, Pass: `password`, DB: `test_db`)

-   **SQLite:** Created dynamically in `./test_data/` during execution.

> **Note:** Failed migration reports and DLQ (Dead Letter Queue) files are saved to `./test_data/` for inspection and are automatically cleaned up before each run.