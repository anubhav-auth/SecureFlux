# SecureFlux: Product Requirements Document

**Document Version:** 1.0
**Status:** Approved for Development
**Last Updated:** [Date]
**Author:** [Student Name]

---

## 1. Product Overview

### 1.1 Product Definition

SecureFlux is a command-line database migration tool that transfers data between PostgreSQL and MySQL databases using in-memory streaming. It is a single, statically-compiled Go binary with zero external runtime dependencies.

### 1.2 Target Users

| User Type | Description | Technical Proficiency |
|-----------|-------------|----------------------|
| **Backend Developer** | Needs to migrate data between environments during development or testing | High |
| **Database Administrator** | Performs scheduled migrations between database systems | High |
| **DevOps Engineer** | Integrates migration into CI/CD pipelines or infrastructure automation | High |
| **Data Engineer** | Moves datasets between systems for analytics or consolidation | Medium-High |

### 1.3 Core Problem Statement

Database migration between heterogeneous systems presents four specific challenges:

1. **Intermediate Disk Storage:** Traditional tools (`pg_dump`, `mysqldump`) serialize entire datasets to disk before import, creating I/O bottlenecks and temporary file management overhead.

2. **Foreign Key Ordering:** Migrating tables with referential integrity constraints fails when child records arrive before parent records. Manual ordering is error-prone and does not scale.

3. **Type System Mismatch:** PostgreSQL and MySQL use different type systems. A `JSONB` column in PostgreSQL has no direct equivalent in MySQL. Manual type mapping is tedious and inconsistent.

4. **All-or-Nothing Failure:** When a single row fails (type error, constraint violation), most tools abort the entire migration, requiring restart from scratch.

### 1.4 Value Delivered

| Problem | SecureFlux Solution | Measurable Benefit |
|---------|--------------------|--------------------|
| Disk I/O bottleneck | Stream data through fixed-size memory buffers | Zero intermediate files; constant memory usage |
| FK ordering failures | Automatic topological sort of tables | Zero manual ordering; no FK violations |
| Type mismatches | Configurable type mapping and transformations | Declarative YAML config; no custom scripts |
| All-or-nothing failure | Dead Letter Queue isolates failed rows | 99%+ rows succeed even with bad data |

### 1.5 Product Boundaries

**SecureFlux IS:**
- A batch migration tool for one-time or scheduled transfers
- A CLI application for automation and scripting
- A single-binary deployment with no dependencies

**SecureFlux IS NOT:**
- A real-time Change Data Capture (CDC) system
- A database replication tool
- A schema design or DDL generation tool
- A GUI application

---

## 2. Core User Scenarios

### Scenario 1: Development Database Refresh

**User:** Backend Developer
**Context:** Developer needs to refresh local MySQL development database with production data snapshot from PostgreSQL.

**Workflow:**
1. Developer downloads latest PostgreSQL backup to staging server
2. Developer runs SecureFlux with source pointing to staging PG, destination to local MySQL
3. SecureFlux automatically orders tables by FK dependencies
4. Data streams through memory; no files created
5. Developer receives summary: 50,000 rows migrated, 3 rows in DLQ, 45 seconds elapsed
6. Developer inspects DLQ file, fixes 3 malformed records manually

**Success Criteria:**
- Migration completes without manual table ordering
- Local MySQL contains complete dataset minus 3 known-bad rows
- No cleanup of temporary files required

---

### Scenario 2: Production System Migration

**User:** Database Administrator
**Context:** Organization migrating from PostgreSQL to MySQL. Schema already created in MySQL. Need to transfer 10M rows across 25 tables with complex FK relationships.

**Workflow:**
1. DBA verifies destination schema exists in MySQL
2. DBA creates `config.yaml` with column transformations (lowercase emails, drop legacy columns)
3. DBA runs SecureFlux in dry-run mode to validate connectivity and schema compatibility
4. DBA runs full migration during maintenance window
5. SecureFlux displays real-time progress: rows/sec, ETA, current table
6. Migration completes; DBA reviews JSON summary report
7. DBA processes DLQ file for 150 failed rows (0.0015% failure rate)

**Success Criteria:**
- All 25 tables migrated in correct FK order
- Transformations applied correctly
- Failure rate <0.01%
- Total time <2 hours for 10M rows

---

### Scenario 3: CI/CD Integration

**User:** DevOps Engineer
**Context:** Automated pipeline needs to reset test database before integration test suite runs.

**Workflow:**
1. Pipeline downloads SecureFlux binary (single `curl` command)
2. Pipeline executes migration with `--quiet` flag for machine-readable output
3. SecureFlux exits with code 0 on success, non-zero on failure
4. Pipeline parses JSON summary for row counts
5. Pipeline proceeds to test execution

**Success Criteria:**
- Binary requires no installation, no dependencies
- Exit codes enable pipeline branching
- JSON output parseable by pipeline tools
- Execution completes in predictable time window

---

### Scenario 4: Pre-Migration Data Audit

**User:** Data Engineer
**Context:** Before migrating customer database, need to identify tables containing PII for compliance review.

**Workflow:**
1. Data Engineer runs SecureFlux in audit mode against source database
2. Tool scans all tables, detecting email patterns, phone numbers, potential SSNs, credit card numbers (Luhn-validated)
3. Tool generates JSON report: table name, column name, pattern type, occurrence count
4. Data Engineer reviews report, flags tables requiring masking transformations
5. Data Engineer updates config.yaml with masking rules before production migration

**Success Criteria:**
- Audit mode is read-only; no data modified
- Report identifies PII locations without exposing actual values
- Output format compatible with compliance tooling

---

### Scenario 5: Partial Migration Recovery

**User:** Database Administrator
**Context:** Previous migration attempt failed at 60% due to network interruption. Need to resume without re-migrating completed tables.

**Workflow:**
1. DBA reviews previous run's summary report showing completed tables
2. DBA creates config excluding already-migrated tables
3. DBA runs SecureFlux with updated config
4. Migration completes remaining 40%
5. DBA verifies full dataset present in destination

**Success Criteria:**
- User can manually specify tables to include/exclude
- No duplicate data in destination from partial re-run

---

## 3. Functional Requirements

### 3.1 Connection Management

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-C01 | System SHALL accept PostgreSQL connection strings in standard DSN format | P0 |
| FR-C02 | System SHALL accept MySQL connection strings in standard DSN format | P0 |
| FR-C03 | System SHALL validate TCP connectivity to source database before migration | P0 |
| FR-C04 | System SHALL validate TCP connectivity to destination database before migration | P0 |
| FR-C05 | System SHALL support TLS-encrypted connections when specified in DSN | P1 |
| FR-C06 | System SHALL reject unencrypted connections by default with override flag `--allow-insecure` | P1 |
| FR-C07 | System SHALL maintain connection pool to destination for concurrent inserts | P1 |
| FR-C08 | System SHALL implement connection retry with exponential backoff (1s, 2s, 4s, 8s) | P1 |

### 3.2 Schema Introspection

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-S01 | System SHALL query source `information_schema` to enumerate all user tables | P0 |
| FR-S02 | System SHALL extract column names, data types, nullability for each table | P0 |
| FR-S03 | System SHALL extract foreign key relationships from source schema | P0 |
| FR-S04 | System SHALL verify destination tables exist before migration begins | P0 |
| FR-S05 | System SHALL report schema mismatch errors with specific column details | P0 |
| FR-S06 | System SHALL support table include/exclude lists in configuration | P1 |

### 3.3 Dependency Resolution

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-D01 | System SHALL construct directed graph from FK relationships | P0 |
| FR-D02 | System SHALL detect circular dependencies in FK graph | P0 |
| FR-D03 | System SHALL abort with error listing involved tables when cycle detected | P0 |
| FR-D04 | System SHALL compute topological sort order using Kahn's algorithm | P0 |
| FR-D05 | System SHALL migrate tables in computed order | P0 |
| FR-D06 | System SHALL log resolved migration order before execution begins | P1 |

### 3.4 Data Streaming

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-T01 | System SHALL use server-side cursors to stream data from source | P0 |
| FR-T02 | System SHALL process data in configurable batch sizes (default: 5000 rows) | P0 |
| FR-T03 | System SHALL execute bulk INSERT statements to destination | P0 |
| FR-T04 | System SHALL wrap each batch insert in a database transaction | P0 |
| FR-T05 | System SHALL rollback transaction on batch failure | P0 |
| FR-T06 | System SHALL implement backpressure when destination is slower than source | P1 |
| FR-T07 | System SHALL support configurable worker count for parallel batch processing | P1 |

### 3.5 Type Mapping

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-M01 | System SHALL map PostgreSQL INTEGER to MySQL INT | P0 |
| FR-M02 | System SHALL map PostgreSQL TEXT to MySQL LONGTEXT | P0 |
| FR-M03 | System SHALL map PostgreSQL VARCHAR(n) to MySQL VARCHAR(n) | P0 |
| FR-M04 | System SHALL map PostgreSQL BOOLEAN to MySQL TINYINT(1) | P0 |
| FR-M05 | System SHALL map PostgreSQL TIMESTAMP to MySQL DATETIME | P0 |
| FR-M06 | System SHALL map PostgreSQL JSONB to MySQL JSON or TEXT (configurable) | P1 |
| FR-M07 | System SHALL map PostgreSQL NUMERIC(p,s) to MySQL DECIMAL(p,s) | P1 |
| FR-M08 | System SHALL map PostgreSQL UUID to MySQL CHAR(36) | P1 |
| FR-M09 | System SHALL map PostgreSQL BYTEA to MySQL BLOB | P2 |
| FR-M10 | System SHALL report unmappable types as errors with column identification | P0 |

### 3.6 Data Transformation

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-X01 | System SHALL apply `lowercase` transformation to string columns | P1 |
| FR-X02 | System SHALL apply `uppercase` transformation to string columns | P1 |
| FR-X03 | System SHALL apply `drop` transformation to exclude columns from migration | P1 |
| FR-X04 | System SHALL apply `default` transformation to substitute NULL values | P1 |
| FR-X05 | System SHALL apply `mask` transformation to redact sensitive data (e.g., `****1234`) | P2 |
| FR-X06 | System SHALL apply `truncate` transformation to limit string length | P2 |
| FR-X07 | System SHALL apply transformations in order specified in configuration | P1 |

### 3.7 Dead Letter Queue

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-Q01 | System SHALL serialize failed rows to JSON Lines file | P0 |
| FR-Q02 | System SHALL include table name, row data, error message, timestamp in DLQ record | P0 |
| FR-Q03 | System SHALL continue migration after writing to DLQ | P0 |
| FR-Q04 | System SHALL enforce configurable error threshold (abort if >N% rows fail) | P1 |
| FR-Q05 | System SHALL write DLQ to configurable file path (default: `./failures.jsonl`) | P1 |

### 3.8 Audit Mode

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-A01 | System SHALL operate in read-only audit mode via `audit` subcommand | P2 |
| FR-A02 | System SHALL detect email patterns using regex | P2 |
| FR-A03 | System SHALL detect phone number patterns using regex | P2 |
| FR-A04 | System SHALL detect SSN patterns (XXX-XX-XXXX) using regex | P2 |
| FR-A05 | System SHALL validate potential credit card numbers using Luhn algorithm | P2 |
| FR-A06 | System SHALL generate JSON report with table, column, pattern type, count | P2 |
| FR-A07 | System SHALL NOT include actual data values in audit report | P2 |

### 3.9 Progress Reporting

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-P01 | System SHALL display current table being migrated | P1 |
| FR-P02 | System SHALL display rows processed count | P1 |
| FR-P03 | System SHALL display throughput in rows/second | P1 |
| FR-P04 | System SHALL display elapsed time | P1 |
| FR-P05 | System SHALL display estimated time remaining | P2 |
| FR-P06 | System SHALL support `--quiet` flag to suppress progress output | P1 |

### 3.10 Summary Reporting

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-R01 | System SHALL generate JSON summary report on completion | P0 |
| FR-R02 | Summary SHALL include total rows read, written, failed per table | P0 |
| FR-R03 | Summary SHALL include total duration | P0 |
| FR-R04 | Summary SHALL include DLQ file path if failures occurred | P0 |
| FR-R05 | Summary SHALL include exit status (success/failure/partial) | P0 |

---

## 4. Technical Requirements

### 4.1 Language & Runtime

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-01 | Implementation language SHALL be Go 1.21 or later | Native concurrency, single binary compilation, strong DB driver ecosystem |
| TR-02 | Binary SHALL be statically compiled with `CGO_ENABLED=0` | Zero runtime dependencies, maximum portability |
| TR-03 | Binary SHALL support Linux AMD64 as primary target | Standard server deployment platform |
| TR-04 | Binary SHALL support macOS ARM64 as secondary target | Developer workstation compatibility |
| TR-05 | Binary SHALL support Windows AMD64 as tertiary target | Enterprise environment compatibility |

### 4.2 Database Drivers

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-06 | PostgreSQL driver SHALL be `github.com/lib/pq` or `github.com/jackc/pgx` | Mature, well-tested, supports server-side cursors |
| TR-07 | MySQL driver SHALL be `github.com/go-sql-driver/mysql` | Standard driver, prepared statement support |
| TR-08 | Drivers SHALL be pinned to specific versions in `go.mod` | Reproducible builds, known compatibility |

### 4.3 Concurrency Architecture

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-09 | Pipeline stages SHALL communicate via buffered channels | Backpressure, memory bounds |
| TR-10 | Fetcher SHALL run as single goroutine per table | Ordered streaming, cursor management |
| TR-11 | Inspector/Transformer SHALL run as worker pool | CPU-bound parallelization |
| TR-12 | Loader SHALL run as single goroutine with transaction batching | Serialized writes, transaction integrity |
| TR-13 | Batch objects SHALL be pooled via `sync.Pool` | GC pressure reduction |

### 4.4 Configuration Management

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-14 | Configuration SHALL be loaded from YAML file | Human-readable, widely supported |
| TR-15 | CLI flags SHALL override configuration file values | Operational flexibility |
| TR-16 | Environment variables SHALL override CLI flags for secrets | Security best practice; no secrets in command history |
| TR-17 | Configuration library SHALL be `spf13/viper` | Hierarchical config, env var support |

### 4.5 CLI Framework

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-18 | CLI framework SHALL be `spf13/cobra` | Subcommand support, auto-generated help |
| TR-19 | CLI SHALL implement `migrate`, `audit`, `version` subcommands | Core functionality separation |
| TR-20 | CLI SHALL implement `--help` for all commands | Usability |
| TR-21 | CLI SHALL validate required flags before execution | Fail-fast on misconfiguration |

### 4.6 Security Constraints

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-22 | Passwords in DSN SHALL be redacted in all log output | Credential protection |
| TR-23 | TLS certificate validation SHALL be enforced by default | Man-in-the-middle prevention |
| TR-24 | Binary SHALL NOT write data to disk except DLQ and reports | Minimize data exposure |
| TR-25 | DLQ file permissions SHALL be set to 0600 (owner read/write only) | Access control |

---

## 5. Non-Functional Requirements

### 5.1 Performance

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-P01 | Migration throughput | ≥10,000 rows/second | Benchmark with 1M row synthetic dataset |
| NFR-P02 | Memory usage during migration | Peak <500MB for 1M rows | `runtime.MemStats` sampling |
| NFR-P03 | Memory stability | No growth over time (steady state) | Memory profile over 10M row migration |
| NFR-P04 | Startup time to first row | <2 seconds | CLI timing |
| NFR-P05 | Binary size | <25MB | `ls -la` on release build |
| NFR-P06 | Worker scaling | Near-linear to 4 workers | Throughput vs worker count benchmark |

### 5.2 Reliability

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-R01 | Row-level failure isolation | Single bad row SHALL NOT fail batch | Integration test with poison row |
| NFR-R02 | Batch-level failure isolation | Single bad batch SHALL NOT halt migration | Integration test with poison batch |
| NFR-R03 | Connection retry | Transient failures recovered within 15s | Network partition test |
| NFR-R04 | Graceful shutdown | SIGINT/SIGTERM triggers clean exit | Signal handling test |
| NFR-R05 | Data integrity | Zero data corruption | Checksum validation source vs destination |

### 5.3 Observability

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-O01 | Structured logging | JSON format to stderr | Log output inspection |
| NFR-O02 | Log levels | DEBUG, INFO, WARN, ERROR controllable via flag | Flag verification |
| NFR-O03 | Progress visibility | Real-time throughput display | Visual verification |
| NFR-O04 | Error attribution | All errors include table, column, row context | Error message inspection |
| NFR-O05 | Completion summary | Machine-parseable JSON summary | JSON schema validation |

### 5.4 Security

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-S01 | Credential handling | No plaintext passwords in logs or errors | Log audit |
| NFR-S02 | TLS enforcement | Connections fail without valid certs (unless overridden) | Connection test with invalid cert |
| NFR-S03 | File permissions | DLQ files created with 0600 permissions | `stat` verification |
| NFR-S04 | No intermediate files | Zero files in /tmp during migration | Filesystem monitoring during migration |

### 5.5 Usability

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-U01 | Zero-install deployment | Binary runs without installation | Fresh VM test |
| NFR-U02 | Help documentation | All flags documented in `--help` | Help output inspection |
| NFR-U03 | Error messages | Actionable remediation guidance | Error message review |
| NFR-U04 | Exit codes | Distinct codes for distinct failure modes | Exit code test matrix |

---

## 6. System Components

### 6.1 Component Architecture Diagram

# SecureFlux Binary Architecture

```text
┌─────────────────────────────────────────────────────────────────────────────┐
│ SecureFlux Binary                                                           │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────┐                                                            │
│  │ CLI Parser  │ Parses args, loads config, initializes components          │
│  └──────┬──────┘                                                            │
│         │                                                                   │
│         ▼                                                                   │
│  ┌─────────────┐                                                            │
│  │ Orchestrator│ Coordinates workflow, manages component lifecycle          │
│  └──────┬──────┘                                                            │
│         │                                                                   │
│   ├────────────────┬────────────────┬────────────────┐                      │
│   ▼                ▼                ▼                ▼                      │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐         │
│  │ Schema      │  │ Dependency  │  │ Config      │  │ Reporter     │        │
│  │ Inspector   │  │ Resolver    │  │ Loader      │  │              │        │
│  └─────────────┘  └─────────────┘  └─────────────┘  └─────────────┘         │
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │ Migration Pipeline                                                   │   │
│  │  ┌─────────┐   ┌──────────┐   ┌───────────┐   ┌─────────┐            │   │
│  │  │ Fetcher │──▶│ Inspector│──▶│Transformer│──▶│ Loader  │            │   │
│  │  └─────────┘   └──────────┘   └───────────┘   └─────────┘            │   │
│  │       │              │                                               │   │
│  │       ▼              ▼                                               │   │
│  │  ┌─────────┐   ┌──────────┐                                          │   │
│  │  │ Batch   │◀──│  DLQ     │─── recycle ───────────────────────────▶  │   │
│  │  │ Pool    │   │ Writer   │                                          │   │
│  │  └─────────┘   └──────────┘                                          │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │ Database Adapters                                                   │    │
│  │  ┌──────────────────┐   ┌──────────────────┐                        │    │
│  │  │ PostgreSQL       │   │ MySQL            │                        │    │
│  │  │ Adapter          │   │ Adapter          │                        │    │
│  │  └──────────────────┘   └──────────────────┘                        │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────────────────┘
```



### 6.2 Component Specifications

#### 6.2.1 CLI Parser

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Parse command-line arguments, validate inputs, route to appropriate handler |
| **Inputs** | `os.Args`, environment variables |
| **Outputs** | Populated `Config` struct, selected subcommand |
| **Dependencies** | `spf13/cobra`, `spf13/viper` |
| **Error Handling** | Exit with code 1 on invalid arguments, print usage |

#### 6.2.2 Config Loader

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Load and validate YAML configuration file |
| **Inputs** | File path from CLI, environment variable overrides |
| **Outputs** | Validated `MigrationConfig` struct |
| **Validation Rules** | Required fields present, batch size > 0, workers > 0 |
| **Error Handling** | Exit with code 1 on invalid config, specific field error messages |

#### 6.2.3 Orchestrator

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Coordinate migration workflow, manage component lifecycle |
| **Inputs** | `MigrationConfig`, source adapter, destination adapter |
| **Outputs** | `MigrationResult` struct |
| **Workflow Steps** | 1) Validate connections 2) Introspect schema 3) Resolve dependencies 4) Execute pipeline per table 5) Generate report |
| **Error Handling** | Aggregate errors, determine exit status, ensure cleanup |

#### 6.2.4 Schema Inspector

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Extract table and column metadata from database |
| **Inputs** | Database adapter, table include/exclude filters |
| **Outputs** | `[]TableMeta` with columns, types, constraints |
| **Queries** | `information_schema.tables`, `information_schema.columns`, `information_schema.key_column_usage` |
| **Error Handling** | Return error if schema query fails |

#### 6.2.5 Dependency Resolver

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Build FK dependency graph, detect cycles, compute migration order |
| **Inputs** | `[]TableMeta` with foreign key definitions |
| **Outputs** | `[]string` ordered table names, or error if cycle detected |
| **Algorithm** | Kahn's algorithm for topological sort |
| **Cycle Detection** | DFS with visited/in-progress markers |
| **Error Handling** | Return error listing all tables in cycle |

#### 6.2.6 Fetcher

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Stream rows from source database in batches |
| **Inputs** | Table name, batch size, source adapter |
| **Outputs** | `chan Batch` (send-only) |
| **Mechanism** | Server-side cursor, `FETCH FORWARD n` |
| **Backpressure** | Blocks on full channel |
| **Error Handling** | Send error on channel, close channel |

#### 6.2.7 Inspector (Data Validator)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Validate data types, detect anomalies |
| **Inputs** | `chan Batch` (receive), column type expectations |
| **Outputs** | `chan Batch` (send) with validation annotations |
| **Concurrency** | Worker pool (configurable count) |
| **Validation** | Type compatibility, NULL constraints |
| **Error Handling** | Flag rows for DLQ, pass valid rows through |

#### 6.2.8 Transformer

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Apply column transformations |
| **Inputs** | `chan Batch` (receive), transformation rules |
| **Outputs** | `chan Batch` (send) with transformed values |
| **Supported Actions** | `lowercase`, `uppercase`, `drop`, `default`, `mask`, `truncate` |
| **Error Handling** | Flag rows for DLQ on transformation failure |

#### 6.2.9 Loader

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Insert batches into destination database |
| **Inputs** | `chan Batch` (receive), destination adapter |
| **Outputs** | `LoadResult` with success/failure counts |
| **Mechanism** | Bulk INSERT with transaction per batch |
| **Failure Handling** | Rollback transaction, send batch to DLQ Writer |

#### 6.2.10 DLQ Writer

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Serialize failed rows to disk |
| **Inputs** | Failed rows, error context |
| **Outputs** | JSON Lines file at configured path |
| **File Format** | One JSON object per line |
| **Concurrency** | Mutex-protected file writes |
| **Error Handling** | Log warning if DLQ write fails, continue migration |

#### 6.2.11 Batch Pool

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Manage reusable batch memory allocations |
| **Mechanism** | `sync.Pool` with pre-allocated slices |
| **Operations** | `Get()` returns empty batch, `Put()` clears and returns batch |
| **Memory Safety** | Clear all data before returning to pool |

#### 6.2.12 Reporter

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Generate progress output and summary reports |
| **Inputs** | Real-time metrics, final `MigrationResult` |
| **Outputs** | Stderr progress lines, JSON summary file |
| **Progress Format** | `[table_name] rows: 50000 | 12500/sec | elapsed: 4s` |
| **Summary Format** | JSON with per-table statistics |

#### 6.2.13 PostgreSQL Adapter

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement `DBAdapter` interface for PostgreSQL |
| **Connection** | `lib/pq` or `pgx` driver |
| **Cursor Support** | `DECLARE ... CURSOR`, `FETCH FORWARD` |
| **Bulk Operations** | Multi-row INSERT, `COPY` protocol (optional) |
| **Type Handling** | Handle JSONB, UUID, ARRAY, TIMESTAMP WITH TIME ZONE |

#### 6.2.14 MySQL Adapter

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement `DBAdapter` interface for MySQL |
| **Connection** | `go-sql-driver/mysql` |
| **Cursor Support** | Streaming via `rows.Next()` with `?interpolateParams=false` |
| **Bulk Operations** | Multi-row INSERT `INSERT INTO t VALUES (...), (...), (...)` |
| **Type Handling** | Handle JSON, DATETIME, DECIMAL |

---

## 7. Inputs & Outputs

### 7.1 System Inputs

#### 7.1.1 Command-Line Arguments

| Input | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `--source` | String (DSN) | Yes | - | Source database connection string |
| `--dest` | String (DSN) | Yes (migrate) | - | Destination database connection string |
| `--config` | String (Path) | No | `./flux_config.yaml` | Configuration file path |
| `--batch-size` | Integer | No | 5000 | Rows per batch |
| `--workers` | Integer | No | 4 | Parallel worker count |
| `--output` | String (Path) | No | `./migration_report.json` | Summary report output path |
| `--dlq-path` | String (Path) | No | `./failures.jsonl` | Dead letter queue file path |
| `--log-level` | String | No | `info` | Logging verbosity (debug/info/warn/error) |
| `--quiet` | Boolean | No | false | Suppress progress output |
| `--allow-insecure` | Boolean | No | false | Allow non-TLS connections |

#### 7.1.2 Configuration File (YAML)

```yaml
version: "1.0"

settings:
  batch_size: 5000
  workers: 4
  error_threshold: 0.05
  timezone: "UTC"

tables:
  include: []          # Empty = all tables
  exclude:
    - "audit_logs"
    - "temp_*"         # Glob pattern support

mappings:
  - table: "users"
    transformations:
      - column: "email"
        action: "lowercase"
      - column: "password_hash"
        action: "drop"
      - column: "ssn"
        action: "mask"
        params:
          visible_chars: 4
          mask_char: "*"
      - column: "created_at"
        target_type: "DATETIME"

type_overrides:
  - source_type: "JSONB"
    target_type: "LONGTEXT"
  - source_type: "UUID"
    target_type: "CHAR(36)"
```

### 7.1.3 Environment Variables

| Variable                   | Purpose                       | Overrides   |
|---------------------------|-------------------------------|-------------|
| `SECUREFLUX_SOURCE_DSN`   | Source connection string       | `--source`  |
| `SECUREFLUX_DEST_DSN`     | Destination connection string  | `--dest`    |
| `SECUREFLUX_LOG_LEVEL`    | Logging verbosity              | `--log-level` |

---

### 7.1.4 Database Inputs

| Input           | Source                    | Description                                   |
|-----------------|---------------------------|-----------------------------------------------|
| Schema metadata | `information_schema`      | Table names, column definitions, foreign keys |
| Row data        | Source database tables    | Actual data to migrate                        |

---

### 7.2 System Outputs

#### 7.2.1 Console Output (Stderr)

**Progress Display** (when not using `--quiet`)
```

[2024-01-15 10:30:01] INFO  Starting migration: source=postgres://...@localhost:5432/source dest=mysql://...@localhost:3306/dest
[2024-01-15 10:30:01] INFO  Resolved table order: customers -> products -> orders -> order_items
[2024-01-15 10:30:01] INFO  [customers] Starting migration
[2024-01-15 10:30:05] INFO  [customers] 25000 rows | 6250/sec | elapsed: 4s
[2024-01-15 10:30:09] INFO  [customers] Completed: 50000 rows in 8s
[2024-01-15 10:30:09] INFO  [products] Starting migration
...
[2024-01-15 10:35:00] INFO  Migration completed: 4 tables, 500000 rows, 12 failures, 5m elapsed
```

Error Output:

```
[2024-01-15 10:30:01] ERROR Connection failed: source database unreachable: dial tcp 127.0.0.1:5432: connect: connection refused
[2024-01-15 10:30:01] ERROR Remediation: Verify source database is running and accessible from this host
```

#### 7.2.2 Summary Report (JSON)

File: `migration_report.json`

```json
{
  "status": "completed_with_errors",
  "started_at": "2024-01-15T10:30:01Z",
  "completed_at": "2024-01-15T10:35:00Z",
  "duration_seconds": 299,
  "source": "postgres://localhost:5432/source",
  "destination": "mysql://localhost:3306/dest",
  "tables": [
    {
      "name": "customers",
      "rows_read": 50000,
      "rows_written": 50000,
      "rows_failed": 0,
      "duration_seconds": 8
    },
    {
      "name": "orders",
      "rows_read": 200000,
      "rows_written": 199988,
      "rows_failed": 12,
      "duration_seconds": 45
    }
  ],
  "totals": {
    "rows_read": 500000,
    "rows_written": 499988,
    "rows_failed": 12,
    "failure_rate": 0.000024
  },
  "dlq_file": "./failures.jsonl",
  "exit_code": 0
}
```


#### 7.2.3 Dead Letter Queue (JSON Lines)

File: `failures.jsonl`

JSON

```
{"timestamp":"2024-01-15T10:32:15Z","table":"orders","row_number":15234,"data":{"id":15234,"customer_id":99999,"total":"invalid"},"error":"type conversion failed: cannot convert 'invalid' to DECIMAL(10,2)","column":"total"}
{"timestamp":"2024-01-15T10:32:16Z","table":"orders","row_number":15890,"data":{"id":15890,"customer_id":88888,"total":100.50},"error":"foreign key violation: customer_id 88888 does not exist in customers","column":"customer_id"}
```

#### 7.2.4 Audit Report (JSON)

File: `audit_report.json` (audit mode only)

JSON

```
{
  "scanned_at": "2024-01-15T10:30:00Z",
  "source": "postgres://localhost:5432/source",
  "tables_scanned": 15,
  "rows_scanned": 500000,
  "findings": [
    {
      "table": "customers",
      "column": "email",
      "pattern": "email",
      "occurrences": 50000,
      "sample_format": "***@***.com"
    },
    {
      "table": "customers",
      "column": "phone",
      "pattern": "phone_us",
      "occurrences": 48500,
      "sample_format": "(XXX) XXX-XXXX"
    },
    {
      "table": "payments",
      "column": "card_number",
      "pattern": "credit_card_luhn",
      "occurrences": 12000,
      "sample_format": "XXXX-XXXX-XXXX-XXXX"
    }
  ],
  "risk_summary": {
    "high": 1,
    "medium": 2,
    "low": 0
  }
}
```

#### 7.2.5 Exit Codes

| Code | Meaning | Condition |
| --- | --- | --- |
| 0 | Success | All rows migrated successfully |
| 0 | Success with warnings | Rows migrated, some in DLQ, below threshold |
| 1 | Configuration error | Invalid CLI args, missing config, parse error |
| 2 | Connection error | Cannot connect to source or destination |
| 3 | Migration failed | Error threshold exceeded |
| 4 | Dependency error | Circular FK dependency detected |
| 5 | Schema error | Incompatible schemas, missing tables |

* * * * *

8\. Constraints & Limitations
-----------------------------

### 8.1 Scope Constraints (Explicitly Out of Scope)

| Constraint | Rationale |
| --- | --- |
| NoSQL databases not supported | Fundamentally different data model; schema inference is research-level problem |
| Real-time CDC not supported | Requires log parsing, persistent state, fundamentally different architecture |
| Schema creation/DDL generation not supported | Complex dialect translation; user must pre-create destination schema |
| Cloud-managed databases not explicitly supported | May work, but connection handling for RDS IAM auth, Cloud SQL proxy not implemented |
| Stored procedures/triggers not migrated | Procedural SQL is not portable; out of scope |
| Views, materialized views not migrated | Depends on underlying tables; out of scope |
| Sequences/auto-increment not synchronized | User must manage identity columns manually |
| Large objects (BLOBs >10MB) not optimized | May cause memory pressure; documented limitation |
| Partitioned tables not specially handled | Treated as regular tables; partition structure not preserved |

### 8.2 Technical Constraints

| Constraint | Impact | Workaround |
| --- | --- | --- |
| Single-node execution only | Throughput limited by single machine | Sufficient for <100M rows; larger requires sharding strategy |
| No checkpoint/resume | Network failure requires restart | Use smaller table subsets; implement in future version |
| In-memory batches | Row size × batch size must fit in RAM | Reduce batch size for wide tables |
| Sequential table migration | Tables migrated one at a time | Correct for FK ordering; parallel independent tables in future |
| Go's garbage collector | May cause latency spikes under memory pressure | Tuned via GOGC; acceptable for batch workloads |

### 8.3 Data Constraints

| Constraint | Impact |
| --- | --- |
| Maximum row size | Rows >1MB may cause performance degradation |
| Maximum column count | Tested up to 200 columns; beyond may have performance impact |
| Maximum table count | Tested up to 500 tables; dependency graph scales O(V+E) |
| Character encoding | Assumes UTF-8; other encodings may cause issues |
| Timezone handling | All timestamps converted to UTC; original timezone lost |

### 8.4 Security Constraints

| Constraint | Impact |
| --- | --- |
| No encryption for DLQ | Failed rows written as plaintext JSON; user must secure file |
| No credential vault integration | DSN contains plaintext password; use environment variables |
| No audit logging | No immutable record of who ran what migration |
| No role-based access control | Anyone with binary access can migrate |

9\. MVP Definition
------------------

### 9.1 MVP Scope Statement

The Minimum Viable Product demonstrates end-to-end data migration from PostgreSQL to MySQL with automatic FK ordering, in-memory streaming, and basic failure isolation.

### 9.2 MVP Features (Must Have)

| Feature | Acceptance Criteria |
| --- | --- |
| PostgreSQL Source Adapter | Connect, introspect schema, stream rows via cursor |
| MySQL Destination Adapter | Connect, verify tables exist, bulk insert rows |
| CLI with `migrate` command | Parse `--source`, `--dest`, `--batch-size` flags |
| Batch Streaming Pipeline | Fetcher → Loader via channel, configurable batch size |
| Topological Sort | Query FKs, build graph, detect cycles, compute order |
| Basic Type Mapping | INTEGER, TEXT, VARCHAR, BOOLEAN, TIMESTAMP |
| Transaction Batching | One transaction per batch, rollback on failure |
| Dead Letter Queue | Write failed rows to JSON Lines file |
| Basic Progress Output | Print current table, rows processed |
| Exit Codes | 0 for success, non-zero for failure |

### 9.3 MVP Explicitly Excludes

-   Transformations (lowercase, mask, etc.)
-   Audit mode
-   YAML configuration file
-   Worker pool (single-threaded pipeline)
-   TLS enforcement
-   JSON summary report
-   ETA calculation
-   `--quiet` flag

### 9.4 MVP Success Criteria

| Criterion | Target |
| --- | --- |
| Migrate 10-table schema with FKs | Zero FK violations |
| Migrate 100K rows | <60 seconds |
| Handle 10 poison rows | Rows in DLQ, migration completes |
| Binary size | <15MB |
| Memory usage | <200MB peak |

### 9.5 MVP Technical Deliverables

text

```
secureflux/
├── cmd/
│   └── secureflux/
│       └── main.go              # CLI entry point
├── internal/
│   ├── adapter/
│   │   ├── adapter.go           # DBAdapter interface
│   │   ├── postgres.go          # PostgreSQL implementation
│   │   └── mysql.go             # MySQL implementation
│   ├── pipeline/
│   │   ├── fetcher.go           # Source data streaming
│   │   └── loader.go            # Destination bulk insert
│   ├── resolver/
│   │   └── topsort.go           # Dependency resolution
│   ├── dlq/
│   │   └── writer.go            # Dead letter queue
│   └── types/
│       └── batch.go             # Data structures
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

* * * * *

10\. Incremental Build Phases
-----------------------------

### Phase 0: Project Bootstrap (Days 1-2)

Objective: Establish project structure, CI pipeline, development environment.

Deliverables:

-   [ ]  Git repository initialized with `.gitignore`
-   [ ]  `go.mod` with pinned dependencies
-   [ ]  `Makefile` with `build`, `test`, `lint` targets
-   [ ]  GitHub Actions workflow for CI
-   [ ]  `docker-compose.yml` with PostgreSQL and MySQL for testing
-   [ ]  README with setup instructions

Verification:

-   `make build` produces binary
-   `make test` runs (with placeholder tests)
-   CI pipeline passes on push

* * * * *

### Phase 1: Database Connectivity (Days 3-5)

Objective: Establish reliable database connections and schema introspection.

Deliverables:

-   [ ]  `DBAdapter` interface defined
-   [ ]  PostgreSQL adapter: `Open()`, `Close()`, `Ping()`
-   [ ]  MySQL adapter: `Open()`, `Close()`, `Ping()`
-   [ ]  Schema introspection: `GetTables()`, `GetColumns()`, `GetForeignKeys()`
-   [ ]  Unit tests for connection handling
-   [ ]  Integration tests against Docker databases

Verification:

-   Connect to PostgreSQL, list tables
-   Connect to MySQL, list tables
-   Connection failure produces clear error

* * * * *

### Phase 2: Core Pipeline (Days 6-10)

Objective: Implement streaming data transfer without ordering or error handling.

Deliverables:

-   [ ]  `Batch` data structure
-   [ ]  `Fetcher`: server-side cursor, batch reading
-   [ ]  `Loader`: bulk INSERT with transaction
-   [ ]  Channel-based Fetcher→Loader pipeline
-   [ ]  Basic type mapping (5 core types)
-   [ ]  Single-table migration working

Verification:

-   Migrate single table (1000 rows) from PG to MySQL
-   Data integrity verified via row count comparison
-   Memory stable during transfer

* * * * *

### Phase 3: Dependency Resolution (Days 11-14)

Objective: Automatic table ordering based on FK constraints.

Deliverables:

-   [ ]  Graph construction from FK metadata
-   [ ]  Cycle detection via DFS
-   [ ]  Topological sort via Kahn's algorithm
-   [ ]  Integration with Orchestrator
-   [ ]  Multi-table migration in correct order

Verification:

-   Migrate 5-table schema with FK chain
-   Zero FK violation errors
-   Cycle detection produces clear error message

* * * * *

### Phase 4: Failure Isolation (Days 15-18)

Objective: Implement DLQ and error threshold handling.

Deliverables:

-   [ ]  DLQ Writer component
-   [ ]  Transaction rollback on batch failure
-   [ ]  Row-level error capture
-   [ ]  Error threshold configuration
-   [ ]  Abort when threshold exceeded

Verification:

-   Migration with 10 poison rows completes
-   10 rows in DLQ file with correct format
-   Migration with >5% failures aborts (threshold test)

* * * * *

### Phase 5: CLI & Configuration (Days 19-22)

Objective: Full CLI interface and YAML configuration support.

Deliverables:

-   [ ]  `cobra` CLI with `migrate`, `version` subcommands
-   [ ]  All flags implemented (`--source`, `--dest`, `--config`, etc.)
-   [ ]  `viper` configuration loading
-   [ ]  Environment variable support
-   [ ]  Flag validation and error messages

Verification:

-   `secureflux migrate --help` shows all options
-   Config file overrides work
-   Invalid config produces actionable error

* * * * *

### Phase 6: Transformations (Days 23-26)

Objective: Implement column transformation engine.

Deliverables:

-   [ ]  `Transformer` pipeline stage
-   [ ]  `lowercase`, `uppercase` actions
-   [ ]  `drop` action (exclude column)
-   [ ]  `default` action (NULL substitution)
-   [ ]  YAML mapping configuration parsing

Verification:

-   Migrate with email lowercase transformation
-   Migrate with column dropped
-   Verify transformations in destination data

* * * * *

### Phase 7: Observability (Days 27-30)

Objective: Progress reporting, logging, summary generation.

Deliverables:

-   [ ]  `zerolog` structured logging
-   [ ]  Real-time progress display (rows/sec, current table)
-   [ ]  JSON summary report generation
-   [ ]  `--quiet` mode
-   [ ]  `--log-level` control

Verification:

-   Progress updates visible during migration
-   JSON report valid and complete
-   `--quiet` suppresses output, JSON still generated

* * * * *

### Phase 8: Testing & Polish (Days 31-35)

Objective: Comprehensive testing, documentation, performance validation.

Deliverables:

-   [ ]  Unit test coverage >80%
-   [ ]  Integration test suite
-   [ ]  Performance benchmark (1M rows)
-   [ ]  README with examples
-   [ ]  Inline code documentation

Verification:

-   All tests pass
-   1M row benchmark meets throughput target
-   Fresh user can run migration from README

* * * * *

### Phase 9: Audit Mode (Days 36-40) [Stretch]

Objective: Implement read-only PII detection.

Deliverables:

-   [ ]  `audit` subcommand
-   [ ]  Email, phone, SSN regex patterns
-   [ ]  Luhn algorithm for credit cards
-   [ ]  JSON audit report generation

Verification:

-   Audit mode is read-only (no writes)
-   Detects known PII patterns in test data
-   Report format matches specification

* * * * *

11\. v1 Launch Requirements
---------------------------

### 11.1 Feature Completeness

| Requirement | Status Criteria |
| --- | --- |
| PostgreSQL → MySQL migration | End-to-end functional |
| PostgreSQL → PostgreSQL migration | End-to-end functional |
| FK dependency resolution | Tested with 20+ table schema |
| All P0 functional requirements | Implemented and tested |
| All P1 functional requirements | Implemented and tested |
| DLQ functionality | Tested with various failure types |
| All transformations (lowercase, uppercase, drop, default) | Implemented and tested |
| CLI fully functional | All documented flags work |
| Configuration file support | YAML loading validated |

### 11.2 Quality Gates

| Gate | Criteria |
| --- | --- |
| Unit Test Coverage | ≥80% line coverage |
| Integration Tests | All scenarios in Section 2 pass |
| Performance Benchmark | ≥10,000 rows/sec for 1M row migration |
| Memory Stability | Peak <500MB, no growth over 1M rows |
| Binary Size | <25MB |
| Zero Critical Bugs | No data corruption, no crashes |
| Documentation Complete | README enables first migration in <15 min |

### 11.3 Testing Requirements

#### 11.3.1 Unit Tests

| Component | Minimum Test Cases |
| --- | --- |
| Topological Sort | Empty graph, linear chain, diamond, cycle detection |
| Type Mapper | All 10 type mappings, unknown type handling |
| Transformer | Each action type, invalid input handling |
| DLQ Writer | Valid write, file permission error, concurrent writes |
| Config Loader | Valid YAML, missing fields, invalid values |

#### 11.3.2 Integration Tests

| Scenario | Setup | Assertion |
| --- | --- | --- |
| Empty database | 0 tables | Clean exit, empty report |
| Single table, no FK | 1 table, 1000 rows | All rows in destination |
| FK chain | 3 tables, parent→child→grandchild | Zero FK violations |
| Poison rows | 1000 rows, 10 invalid | 990 migrated, 10 in DLQ |
| Large batch | 1M rows, single table | Throughput ≥10K/sec, memory stable |
| Cycle detection | A→B→A circular FK | Exit code 4, clear error message |
| Type mapping | All supported types | Data integrity preserved |
| Transformations | Email lowercase, column drop | Transformations applied correctly |

#### 11.3.3 Performance Tests

| Test | Method | Target |
| --- | --- | --- |
| Throughput | 1M rows, 5 columns, INT/VARCHAR | ≥10,000 rows/sec |
| Wide table | 100K rows, 100 columns | ≥5,000 rows/sec |
| Memory | 10M rows, monitor RSS | Peak <500MB, no growth |
| Startup | Empty migration | <2 seconds to exit |

### 11.4 Documentation Requirements

| Document | Content |
| --- | --- |
| README.md | Installation, quick start, CLI reference, examples |
| CONFIG.md | Full YAML schema documentation with examples |
| CONTRIBUTING.md | Development setup, testing instructions |
| CHANGELOG.md | Version history with breaking changes |
| Inline Comments | All exported functions documented |

### 11.5 Operational Requirements

| Requirement | Specification |
| --- | --- |
| Binary Distribution | GitHub Releases with Linux/macOS/Windows binaries |
| Versioning | Semantic versioning (v1.0.0) |
| Checksums | SHA256 checksums for all binaries |
| Release Notes | Features, bug fixes, breaking changes |

### 11.6 v1 Feature Freeze Scope

Included in v1:

-   PostgreSQL source adapter
-   MySQL source and destination adapters
-   Full CLI interface
-   YAML configuration
-   Topological sort with cycle detection
-   Batch streaming pipeline
-   Type mapping (10 core types)
-   Transformations (lowercase, uppercase, drop, default)
-   DLQ with JSON Lines format
-   Progress display and JSON summary
-   TLS support with override flag

Deferred to v1.1+:

-   Audit mode (P2)
-   `mask` transformation
-   `truncate` transformation
-   SQL Server adapter
-   Checkpoint/resume
-   Parallel table migration

### 11.7 Launch Checklist

```
Pre-Launch:
[ ] All P0/P1 functional requirements implemented
[ ] Unit test coverage ≥80%
[ ] All integration tests pass
[ ] Performance benchmarks meet targets
[ ] README enables successful migration in <15 minutes
[ ] No open critical/high severity bugs
[ ] Code reviewed and merged to main branch
[ ] Version tagged in git (v1.0.0)

Launch:
[ ] Binaries built for Linux/macOS/Windows
[ ] SHA256 checksums generated
[ ] GitHub Release created with binaries and checksums
[ ] Release notes published
[ ] README updated with installation instructions

Post-Launch:
[ ] Monitor GitHub issues for bug reports
[ ] Respond to first-week issues within 24 hours
```


## 12. Additional Technical & Strategic Details

### 12.1 Competitive Landscape

A concise evaluation of existing tools clarifies SecureFlux’s differentiation and justifies its existence.

#### pg_dump / mysqldump
- **Strengths:** Stable, native utilities; widely supported.
- **Limitations:** Disk-based dumps, no FK ordering, no transformations, no DLQ, no heterogeneous migration.
- **SecureFlux Advantage:** In-memory streaming, automatic dependency ordering, failure isolation, declarative transformations.

#### pgloader
- **Strengths:** Mature PG→MySQL migration; high throughput.
- **Limitations:** Installation complexity, limited observability, not single-binary, hard to integrate into CI pipelines.
- **SecureFlux Advantage:** Single static binary, stronger DLQ/reporting, predictable pipeline semantics.

#### AWS SCT (Schema Conversion Tool)
- **Strengths:** Enterprise-grade cross-engine migration; schema conversion support.
- **Limitations:** Heavy GUI workflow, AWS ecosystem dependency, slow for iterative workflows.
- **SecureFlux Advantage:** Lightweight CLI tool, no dependencies, developer-first operational design.

#### Airbyte / Fivetran
- **Strengths:** Managed ELT systems with wide connector support.
- **Limitations:** Overkill for one-time migrations; expensive; not FK-preserving; not deterministic.
- **SecureFlux Advantage:** Batch, deterministic, FK-consistent migrations with full transparency.

---

### 12.2 Go Runtime Characteristics

#### Goroutines vs Worker Pools
- Goroutines provide low-cost concurrency for validation and transformation tasks.
- A worker pool limits parallelism for predictability and memory stability.

#### Channel Backpressure Mechanics
- Buffered channels naturally slow upstream stages when Loader becomes a bottleneck.
- Prevents unbounded memory use and avoids overloading the destination DB.

#### Memory Pooling Strategies
- `sync.Pool` used for batch recycling reduces garbage collection pressure.
- Ensures stable memory even at multi-million row scale.

#### Cursor Lifecycle Management
- PostgreSQL server-side cursors used for constant-memory streaming.
- Lifecycle strictly controlled: `DECLARE CURSOR`, `FETCH`, `CLOSE` per table.
- Avoids materializing full tables in memory.

---

### 12.3 Failure Semantics & Guarantees

#### Batch Delivery Semantics
- **At-most-once** (default): failed batches not retried; prevents duplicates.
- **At-least-once** possible with retries in future versions but excluded from v1.

#### Deterministic Table Ordering
- Topological sort produces a single deterministic sequence.
- User include/exclude filters applied *before* dependency resolution.
- Overrides never break FK correctness without explicit user acknowledgment.

#### Isolation Guarantees Under Transformations
- Transformations applied inside a batch before insert.
- Batch insert is atomic:
  - Success → all rows stored  
  - Failure → no partial rows written  
- Ensures consistent end-to-end data state.

---

### 12.4 Dataset Scale Assumptions

#### Small (<1M rows)
- Common dev/test refresh case.
- Fast migrations, minimal tuning required.

#### Medium (1–20M rows)
- Primary expected usage tier for v1.
- Requires configured batch size and worker counts.

#### Large (20–100M rows)
- Feasible with careful tuning.
- Destination DB write throughput becomes primary constraint.
- May benefit from table-level parallelism in future versions.

---

### 12.5 Observability Strategy

#### Log Schema
Structured JSON logs ensure deterministic machine parsing:

```json
{
  "timestamp": "...",
  "level": "info",
  "component": "loader",
  "table": "orders",
  "batch_id": "batch-000123",
  "message": "insert completed",
  "context": {
    "rows": 5000,
    "duration_ms": 42
  }
}
```


#### Correlation IDs

-   One correlation ID generated per migration run.

-   Propagated across all log entries, reports, DLQ events.

-   Enables full cross-stage traceability.

#### Batch IDs

-   Deterministic sequence (`batch-000001`, `batch-000002`, ...).

-   Assigned by Fetcher and preserved through all pipeline stages.

-   Links DLQ entries, errors, and performance metrics back to an exact batch.


* * * * *

Appendix A: Type Mapping Reference
----------------------------------

| PostgreSQL Type | MySQL Type | Notes |
| --- | --- | --- |
| `INTEGER` | `INT` | Direct mapping |
| `BIGINT` | `BIGINT` | Direct mapping |
| `SMALLINT` | `SMALLINT` | Direct mapping |
| `SERIAL` | `INT AUTO_INCREMENT` | Identity handling |
| `NUMERIC(p,s)` | `DECIMAL(p,s)` | Precision preserved |
| `REAL` | `FLOAT` | Direct mapping |
| `DOUBLE PRECISION` | `DOUBLE` | Direct mapping |
| `BOOLEAN` | `TINYINT(1)` | 0/1 mapping |
| `CHAR(n)` | `CHAR(n)` | Direct mapping |
| `VARCHAR(n)` | `VARCHAR(n)` | Direct mapping |
| `TEXT` | `LONGTEXT` | Unbounded text |
| `BYTEA` | `LONGBLOB` | Binary data |
| `TIMESTAMP` | `DATETIME(6)` | Microsecond precision |
| `TIMESTAMPTZ` | `DATETIME(6)` | Converted to UTC |
| `DATE` | `DATE` | Direct mapping |
| `TIME` | `TIME` | Direct mapping |
| `UUID` | `CHAR(36)` | String representation |
| `JSONB` | `JSON` or `LONGTEXT` | Configurable |
| `ARRAY` | Not supported | Error |
| `GEOMETRY` | Not supported | Error |

* * * * *

Appendix B: Error Code Reference
--------------------------------

| Code | Name | Description | User Action |
| --- | --- | --- | --- |
| `E001` | `CONFIG_INVALID` | Configuration file parse error | Check YAML syntax |
| `E002` | `CONFIG_MISSING_REQUIRED` | Required field missing | Add required field to config |
| `E010` | `CONN_SOURCE_FAILED` | Cannot connect to source database | Verify source DSN, network access |
| `E011` | `CONN_DEST_FAILED` | Cannot connect to destination database | Verify destination DSN, network access |
| `E012` | `CONN_TLS_FAILED` | TLS handshake failed | Check certificates or use `--allow-insecure` |
| `E020` | `SCHEMA_TABLE_MISSING` | Destination table does not exist | Create table in destination |
| `E021` | `SCHEMA_COLUMN_MISMATCH` | Column type incompatible | Adjust type mapping in config |
| `E022` | `SCHEMA_TYPE_UNSUPPORTED` | Source type has no mapping | Use custom type_override |
| `E030` | `DEP_CYCLE_DETECTED` | Circular foreign key dependency | Manually break cycle or exclude table |
| `E040` | `MIGRATION_THRESHOLD_EXCEEDED` | Error rate exceeded threshold | Review DLQ, fix source data |
| `E041` | `MIGRATION_BATCH_FAILED` | Entire batch failed to insert | Check DLQ for details |
| `E050` | `DLQ_WRITE_FAILED` | Cannot write to DLQ file | Check file permissions, disk space |
| `E060` | `TRANSFORM_FAILED` | Transformation produced error | Check transformation config |

* * * * *

Appendix C: Sample Test Data Schema
-----------------------------------

SQL

```
-- PostgreSQL Source Schema
CREATE TABLE customers (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    name TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE products (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    price NUMERIC(10,2),
    metadata JSONB
);

CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    customer_id INTEGER REFERENCES customers(id),
    total NUMERIC(10,2),
    status VARCHAR(50),
    ordered_at TIMESTAMPTZ
);

CREATE TABLE order_items (
    id SERIAL PRIMARY KEY,
    order_id INTEGER REFERENCES orders(id),
    product_id INTEGER REFERENCES products(id),
    quantity INTEGER,
    unit_price NUMERIC(10,2)
);

-- Expected migration order: customers, products, orders, order_items
```

* * * * *
