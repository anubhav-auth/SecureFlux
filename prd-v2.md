# Synq: Product Requirements Document — Version 2.0

**Document Version:** 2.0
**Status:** Approved for Development
**Previous Version:** 1.0 (Phases 0-9 Complete)
**Last Updated:** [Date]
**Author:** [Student Name]

---

## Executive Summary: The v2 Pivot

### Current State (v1 Complete)

Synq v1 is a production-ready PostgreSQL-to-MySQL migration tool with:
- Automatic FK-based topological sorting
- In-memory batch streaming pipeline
- Dead Letter Queue for failure isolation
- Configurable transformations
- Audit mode for PII detection
- Comprehensive CLI and YAML configuration

### Strategic Vision (v2)

Synq v2 transforms from a point-to-point tool into a **Universal N×N Migration Platform** using a Hub-and-Spoke architecture. Adding one new adapter immediately enables migration to/from all existing adapters.

| Metric | v1 | v2 Target |
|--------|-----|-----------|
| Supported Sources | 1 (PostgreSQL) | N (Pluggable) |
| Supported Destinations | 1 (MySQL) | N (Pluggable) |
| Migration Paths | 1 | N² |
| Adapter Implementation Cost | Full pipeline rewrite | Single interface implementation |

### Architectural Transformation

```
v1 Architecture (Point-to-Point):
┌────────────┐ ┌────────────┐
│ PostgreSQL │ ──── Hardcoded ───▶ │ MySQL │
│ Adapter │ Pipeline │ Adapter │
└────────────┘ └────────────┘

v2 Architecture (Hub-and-Spoke):
┌────────────┐ ┌────────────┐
│ PostgreSQL │──┐ ┌──│ MySQL │
└────────────┘ │ │ └────────────┘
┌────────────┐ │ ┌──────────┐ │ ┌────────────┐
│ MongoDB │──┼─▶│ Generic │──┼─▶│ MongoDB │
└────────────┘ │ │ Record │ │ └────────────┘
┌────────────┐ │ │ (Hub) │ │ ┌────────────┐
│ SQLite │──┤ └──────────┘ ├──│ SQLite │
└────────────┘ │ │ │ └────────────┘
┌────────────┐ │ ▼ │ ┌────────────┐
│ Kafka │──┘ ┌──────────┐ └──│ Kafka │
└────────────┘ │ Strategy │ └────────────┘
│ Layer │
└──────────┘
```


---

## 1. Product Overview

### 1.1 Product Definition

Synq is a command-line database migration tool that transfers data between heterogeneous data systems using in-memory streaming. It is a single, statically-compiled Go binary with zero external runtime dependencies.

**v2 Enhancement:** Synq v2 introduces a universal adapter architecture enabling N×N migration paths between any supported source and destination systems.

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

**v2 Additional Challenge:**

5. **Adapter Proliferation:** Point-to-point tools require N² implementations to support N systems. Adding MongoDB support to a PG→MySQL tool traditionally requires complete rewrites of both source and destination logic.

### 1.4 Value Delivered

| Problem | Synq Solution | Measurable Benefit |
|---------|--------------------|--------------------|
| Disk I/O bottleneck | Stream data through fixed-size memory buffers | Zero intermediate files; constant memory usage |
| FK ordering failures | Automatic topological sort of tables | Zero manual ordering; no FK violations |
| Type mismatches | Configurable type mapping and transformations | Declarative YAML config; no custom scripts |
| All-or-nothing failure | Dead Letter Queue isolates failed rows | 99%+ rows succeed even with bad data |
| Adapter proliferation (v2) | Hub-and-spoke architecture with universal record format | 1 adapter implementation = N new migration paths |

### 1.5 Product Boundaries

**Synq IS:**
- A batch migration tool for one-time or scheduled transfers
- A CLI application for automation and scripting
- A single-binary deployment with no dependencies
- A universal adapter platform supporting SQL and NoSQL systems (v2)

**Synq IS NOT:**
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
2. Developer runs Synq with source pointing to staging PG, destination to local MySQL
3. Synq automatically orders tables by FK dependencies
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
3. DBA runs Synq in dry-run mode to validate connectivity and schema compatibility
4. DBA runs full migration during maintenance window
5. Synq displays real-time progress: rows/sec, ETA, current table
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
1. Pipeline downloads Synq binary (single `curl` command)
2. Pipeline executes migration with `--quiet` flag for machine-readable output
3. Synq exits with code 0 on success, non-zero on failure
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
1. Data Engineer runs Synq in audit mode against source database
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
3. DBA runs Synq with updated config
4. Migration completes remaining 40%
5. DBA verifies full dataset present in destination

**Success Criteria:**
- User can manually specify tables to include/exclude
- No duplicate data in destination from partial re-run

---

### Scenario 6: MongoDB to PostgreSQL Migration (v2)

**User:** Data Engineer
**Context:** Organization consolidating MongoDB collections into PostgreSQL for unified analytics. Documents have varied schemas.

**Workflow:**
1. Data Engineer runs `synq adapters` to verify MongoDB and PostgreSQL support
2. Data Engineer runs `synq validate` to check connectivity and compatibility
3. Synq detects MongoDB lacks FK dependencies; applies alphabetical ordering strategy
4. Data Engineer configures document flattening in YAML config
5. Data Engineer runs migration; MongoDB documents converted to PostgreSQL rows
6. Summary report shows successful migration with type conversion statistics

**Success Criteria:**
- MongoDB collections discovered automatically
- No FK ordering attempted (correctly bypassed)
- Documents converted to relational rows
- BSON types correctly mapped to PostgreSQL types

---

### Scenario 7: Cross-System Data Consolidation (v2)

**User:** Data Engineer
**Context:** Need to consolidate data from SQLite (mobile app), PostgreSQL (web backend), and MySQL (legacy system) into a single MongoDB data lake.

**Workflow:**
1. Data Engineer runs three separate migrations to MongoDB
2. Each migration uses appropriate source adapter
3. Data from all systems consolidated in MongoDB collections
4. Synq applies consistent transformations across all sources

**Success Criteria:**
- All three source types work seamlessly
- MongoDB destination handles all source schemas
- Consistent transformation behavior across sources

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
| FR-C09 | System SHALL accept SQLite file paths in DSN format (v2) | P0 |
| FR-C10 | System SHALL accept MongoDB connection strings in standard DSN format (v2) | P0 |
| FR-C11 | System SHALL dynamically select adapter based on DSN scheme (v2) | P0 |

### 3.2 Schema Introspection

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-S01 | System SHALL query source `information_schema` to enumerate all user tables | P0 |
| FR-S02 | System SHALL extract column names, data types, nullability for each table | P0 |
| FR-S03 | System SHALL extract foreign key relationships from source schema | P0 |
| FR-S04 | System SHALL verify destination tables exist before migration begins | P0 |
| FR-S05 | System SHALL report schema mismatch errors with specific column details | P0 |
| FR-S06 | System SHALL support table include/exclude lists in configuration | P1 |
| FR-S07 | System SHALL abstract tables/collections/topics as "Resources" (v2) | P0 |
| FR-S08 | System SHALL handle schema-less sources gracefully (v2) | P0 |
| FR-S09 | System SHALL infer schema from first N records when not provided (v2) | P2 |

### 3.3 Dependency Resolution

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-D01 | System SHALL construct directed graph from FK relationships | P0 |
| FR-D02 | System SHALL detect circular dependencies in FK graph | P0 |
| FR-D03 | System SHALL abort with error listing involved tables when cycle detected | P0 |
| FR-D04 | System SHALL compute topological sort order using Kahn's algorithm | P0 |
| FR-D05 | System SHALL migrate tables in computed order | P0 |
| FR-D06 | System SHALL log resolved migration order before execution begins | P1 |
| FR-D07 | System SHALL support pluggable dependency resolution strategies (v2) | P0 |
| FR-D08 | System SHALL skip dependency resolution when source lacks capability (v2) | P0 |
| FR-D09 | System SHALL support alphabetical ordering strategy (v2) | P0 |
| FR-D10 | System SHALL support explicit user-defined ordering strategy (v2) | P1 |
| FR-D11 | System SHALL support no-ordering (discovery order) strategy (v2) | P1 |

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
| FR-T08 | System SHALL process data through GenericRecord/GenericBatch structures (v2) | P0 |
| FR-T09 | System SHALL support non-transactional destinations (v2) | P0 |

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
| FR-M11 | System SHALL support pluggable type mapping strategies (v2) | P0 |
| FR-M12 | System SHALL support cross-system type mapping registry (v2) | P0 |
| FR-M13 | System SHALL map MongoDB ObjectId to string representation (v2) | P0 |
| FR-M14 | System SHALL map MongoDB Date to appropriate temporal types (v2) | P0 |
| FR-M15 | System SHALL map SQL rows to MongoDB documents (v2) | P0 |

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
| FR-X08 | System SHALL apply `flatten` transformation for nested documents (v2) | P2 |

### 3.7 Dead Letter Queue

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-Q01 | System SHALL serialize failed rows to JSON Lines file | P0 |
| FR-Q02 | System SHALL include table name, row data, error message, timestamp in DLQ record | P0 |
| FR-Q03 | System SHALL continue migration after writing to DLQ | P0 |
| FR-Q04 | System SHALL enforce configurable error threshold (abort if >N% rows fail) | P1 |
| FR-Q05 | System SHALL write DLQ to configurable file path (default: `./failures.jsonl`) | P1 |
| FR-Q06 | System SHALL accept GenericRecord format for DLQ entries (v2) | P0 |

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
| FR-R06 | Summary SHALL include source and destination adapter types (v2) | P0 |
| FR-R07 | Summary SHALL include strategy used for dependency resolution (v2) | P1 |

### 3.11 Adapter Management (v2)

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-AM01 | System SHALL maintain registry of available adapters | P0 |
| FR-AM02 | System SHALL support `synq adapters` command to list adapters | P0 |
| FR-AM03 | System SHALL support `synq adapters info <scheme>` for adapter details | P1 |
| FR-AM04 | System SHALL query adapter capabilities before pipeline construction | P0 |
| FR-AM05 | System SHALL support bidirectional adapters (source AND destination) | P0 |
| FR-AM06 | System SHALL support `synq validate` for pre-flight checks | P1 |

### 3.12 Backwards Compatibility (v2)

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-BC01 | Existing v1 CLI commands SHALL work without modification | P0 |
| FR-BC02 | Existing v1 YAML configs SHALL be accepted with deprecation warning | P0 |
| FR-BC03 | Default behavior for PG→MySQL SHALL match v1 exactly | P0 |
| FR-BC04 | All v1 exit codes SHALL remain unchanged | P0 |
| FR-BC05 | DLQ format SHALL remain JSON Lines compatible | P0 |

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
| TR-09 | SQLite driver SHALL be `modernc.org/sqlite` or `github.com/mattn/go-sqlite3` (v2) | Pure Go or CGO option |
| TR-10 | MongoDB driver SHALL be `go.mongodb.org/mongo-driver` (v2) | Official MongoDB driver |

### 4.3 Concurrency Architecture

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-11 | Pipeline stages SHALL communicate via buffered channels | Backpressure, memory bounds |
| TR-12 | Fetcher SHALL run as single goroutine per table | Ordered streaming, cursor management |
| TR-13 | Inspector/Transformer SHALL run as worker pool | CPU-bound parallelization |
| TR-14 | Loader SHALL run as single goroutine with transaction batching | Serialized writes, transaction integrity |
| TR-15 | Batch objects SHALL be pooled via `sync.Pool` | GC pressure reduction |
| TR-16 | GenericRecord objects SHALL be pooled per batch (v2) | Memory efficiency for universal format |

### 4.4 Configuration Management

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-17 | Configuration SHALL be loaded from YAML file | Human-readable, widely supported |
| TR-18 | CLI flags SHALL override configuration file values | Operational flexibility |
| TR-19 | Environment variables SHALL override CLI flags for secrets | Security best practice; no secrets in command history |
| TR-20 | Configuration library SHALL be `spf13/viper` | Hierarchical config, env var support |
| TR-21 | Configuration SHALL support v1 format with deprecation warnings (v2) | Backwards compatibility |

### 4.5 CLI Framework

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-22 | CLI framework SHALL be `spf13/cobra` | Subcommand support, auto-generated help |
| TR-23 | CLI SHALL implement `migrate`, `audit`, `version` subcommands | Core functionality separation |
| TR-24 | CLI SHALL implement `--help` for all commands | Usability |
| TR-25 | CLI SHALL validate required flags before execution | Fail-fast on misconfiguration |
| TR-26 | CLI SHALL implement `adapters` subcommand (v2) | Adapter discovery |
| TR-27 | CLI SHALL implement `validate` subcommand (v2) | Pre-flight validation |

### 4.6 Security Constraints

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-28 | Passwords in DSN SHALL be redacted in all log output | Credential protection |
| TR-29 | TLS certificate validation SHALL be enforced by default | Man-in-the-middle prevention |
| TR-30 | Binary SHALL NOT write data to disk except DLQ and reports | Minimize data exposure |
| TR-31 | DLQ file permissions SHALL be set to 0600 (owner read/write only) | Access control |

### 4.7 Adapter Architecture (v2)

| ID | Requirement | Rationale |
|----|-------------|-----------|
| TR-32 | Adapters SHALL implement segregated SourceAdapter and DestinationAdapter interfaces | Interface segregation principle |
| TR-33 | Adapters SHALL declare capabilities via Capabilities() method | Dynamic pipeline configuration |
| TR-34 | Adapters SHALL be registered at init time with global registry | Plugin architecture |
| TR-35 | Adapter factories SHALL accept generic AdapterConfig | Uniform instantiation |
| TR-36 | Adapters SHALL be instantiated based on DSN scheme parsing | Dynamic adapter selection |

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
| NFR-P07 | GenericRecord overhead (v2) | <10% throughput reduction vs v1 | Benchmark PG→MySQL v1 vs v2 |
| NFR-P08 | Adapter instantiation time (v2) | <100ms | Profiling |

### 5.2 Reliability

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-R01 | Row-level failure isolation | Single bad row SHALL NOT fail batch | Integration test with poison row |
| NFR-R02 | Batch-level failure isolation | Single bad batch SHALL NOT halt migration | Integration test with poison batch |
| NFR-R03 | Connection retry | Transient failures recovered within 15s | Network partition test |
| NFR-R04 | Graceful shutdown | SIGINT/SIGTERM triggers clean exit | Signal handling test |
| NFR-R05 | Data integrity | Zero data corruption | Checksum validation source vs destination |
| NFR-R06 | Adapter isolation (v2) | Adapter failure SHALL NOT crash binary | Fault injection test |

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

### 5.6 Extensibility (v2)

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-EX01 | New adapter implementation | <500 lines of Go for basic adapter | Code review |
| NFR-EX02 | New strategy implementation | <100 lines of Go | Code review |
| NFR-EX03 | Adapter test suite | Standardized test harness for adapter validation | Test suite execution |

---

## 6. System Components

### 6.1 Component Architecture Diagram (v2)

```
┌─────────────────────────────────────────────────────────────────────────────────────┐
│ Synq v2 Binary │
├─────────────────────────────────────────────────────────────────────────────────────┤
│ │
│ ┌─────────────┐ │
│ │ CLI Parser │ (Enhanced: dynamic adapter selection) │
│ └──────┬──────┘ │
│ │ │
│ ▼ │
│ ┌─────────────────────────────────────────────────────────────────────────────┐ │
│ │ Adapter Registry │ │
│ │ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ │ │
│ │ │ PostgreSQL │ │ MySQL │ │ MongoDB │ │ SQLite │ ... │ │
│ │ │ Adapter │ │ Adapter │ │ Adapter │ │ Adapter │ │ │
│ │ └──────────────┘ └──────────────┘ └──────────────┘ └──────────────┘ │ │
│ └─────────────────────────────────────────────────────────────────────────────┘ │
│ │ │
│ ▼ │
│ ┌─────────────────────────────────────────────────────────────────────────────┐ │
│ │ Strategy Layer │ │
│ │ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ │ │
│ │ │ Dependency │ │ Type Mapping │ │ Transform │ │ │
│ │ │ Strategies │ │ Strategies │ │ Strategies │ │ │
│ │ └──────────────┘ └──────────────┘ └──────────────┘ │ │
│ └─────────────────────────────────────────────────────────────────────────────┘ │
│ │ │
│ ▼ │
│ ┌─────────────────────────────────────────────────────────────────────────────┐ │
│ │ Universal Pipeline │ │
│ │ ┌───────────┐ ┌───────────┐ ┌───────────┐ ┌───────────┐ │ │
│ │ │ Source │──▶│ Inspector │──▶│Transformer│──▶│ Dest │ │ │
│ │ │ Streamer │ │ /Validator│ │ │ │ Writer │ │ │
│ │ └───────────┘ └───────────┘ └───────────┘ └───────────┘ │ │
│ │ │ │ │ │ │ │
│ │ ▼ ▼ ▼ ▼ │ │
│ │ ┌───────────────────────────────────────────────────────────────────┐ │ │
│ │ │ GenericBatch Channel │ │ │
│ │ └───────────────────────────────────────────────────────────────────┘ │ │
│ │ │ │ │
│ │ ▼ │ │
│ │ ┌───────────────────────────────────────────────────────────────────┐ │ │
│ │ │ Type Converter (Source Type → Target Type via GenericRecord) │ │ │
│ │ └───────────────────────────────────────────────────────────────────┘ │ │
│ └─────────────────────────────────────────────────────────────────────────────┘ │
│ │
│ ┌─────────────────────────────────────────────────────────────────────────────┐ │
│ │ Support Components │ │
│ │ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ │ │
│ │ │ DLQ Writer │ │ Reporter │ │ Batch Pool │ │ Record Pool │ │ │
│ │ └──────────────┘ └──────────────┘ └──────────────┘ └──────────────┘ │ │
│ └─────────────────────────────────────────────────────────────────────────────┘ │
│ │
└─────────────────────────────────────────────────────────────────────────────────────┘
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
| **v2 Enhancement** | Dynamic adapter selection based on DSN scheme |

#### 6.2.2 Config Loader

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Load and validate YAML configuration file |
| **Inputs** | File path from CLI, environment variable overrides |
| **Outputs** | Validated `MigrationConfig` struct |
| **Validation Rules** | Required fields present, batch size > 0, workers > 0 |
| **Error Handling** | Exit with code 1 on invalid config, specific field error messages |
| **v2 Enhancement** | Support v1 format with deprecation warnings |

#### 6.2.3 Orchestrator

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Coordinate migration workflow, manage component lifecycle |
| **Inputs** | `MigrationConfig`, source adapter, destination adapter |
| **Outputs** | `MigrationResult` struct |
| **Workflow Steps** | 1) Validate connections 2) Introspect schema 3) Resolve dependencies 4) Execute pipeline per table 5) Generate report |
| **Error Handling** | Aggregate errors, determine exit status, ensure cleanup |
| **v2 Enhancement** | Use adapter registry, query capabilities, select strategies |

#### 6.2.4 Adapter Registry (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Manage adapter discovery, instantiation, and lifecycle |
| **Inputs** | DSN strings, adapter configurations |
| **Outputs** | Instantiated SourceAdapter or DestinationAdapter |
| **Pattern** | Factory pattern with lazy initialization |
| **Thread Safety** | Registry is read-only after init; adapters are goroutine-safe |
| **Registration** | Adapters registered at package init time |

#### 6.2.5 Schema Inspector

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Extract table and column metadata from database |
| **Inputs** | Database adapter, table include/exclude filters |
| **Outputs** | `[]Resource` with columns, types, constraints |
| **Queries** | `information_schema.tables`, `information_schema.columns`, `information_schema.key_column_usage` |
| **Error Handling** | Return error if schema query fails |
| **v2 Enhancement** | Abstracted to work with any SourceAdapter via DiscoverResources() |

#### 6.2.6 Dependency Resolver (v2 Enhanced)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Determine resource migration order based on selected strategy |
| **Inputs** | `[]Resource`, `[]Dependency`, selected `DependencyStrategy` |
| **Outputs** | `[]string` ordered resource names |
| **Strategies** | TopologicalSort, Alphabetical, Explicit, None, Parallel |
| **Error Handling** | Return error for strategy-specific failures (e.g., cycles in topological) |
| **v2 Enhancement** | Strategy is pluggable, selected based on capabilities |

#### 6.2.7 GenericRecord (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Universal representation of a single data record |
| **Fields** | ID, Resource, Data (map[string]any), RawBytes, Metadata, Schema |
| **Memory Layout** | Struct with map[string]any for flexibility |
| **Serialization** | JSON, MessagePack for wire format |
| **Pooling** | Record pools per batch to reduce allocations |

#### 6.2.8 GenericBatch (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Universal batch container for pipeline processing |
| **Fields** | BatchID, Resource, Records, SourceMeta, Errors |
| **Channel Type** | `chan GenericBatch` for pipeline communication |
| **Pooling** | Batch pool via sync.Pool with clear-before-return |

#### 6.2.9 Source Streamer (v2 Enhanced Fetcher)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Stream records from source via SourceAdapter |
| **Inputs** | Resource name, batch size, SourceAdapter |
| **Outputs** | `chan GenericBatch` (send-only) |
| **Mechanism** | Calls SourceAdapter.StreamBatches() |
| **Backpressure** | Blocks on full channel |
| **Error Handling** | Send error on channel, close channel |

#### 6.2.10 Inspector (Data Validator)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Validate data types, detect anomalies |
| **Inputs** | `chan GenericBatch` (receive), column type expectations |
| **Outputs** | `chan GenericBatch` (send) with validation annotations |
| **Concurrency** | Worker pool (configurable count) |
| **Validation** | Type compatibility, NULL constraints |
| **Error Handling** | Flag records for DLQ, pass valid records through |

#### 6.2.11 Transformer

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Apply column transformations |
| **Inputs** | `chan GenericBatch` (receive), transformation rules |
| **Outputs** | `chan GenericBatch` (send) with transformed values |
| **Supported Actions** | `lowercase`, `uppercase`, `drop`, `default`, `mask`, `truncate`, `flatten` |
| **Error Handling** | Flag records for DLQ on transformation failure |

#### 6.2.12 Type Converter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Convert values between type systems |
| **Inputs** | GenericRecord, source schema, target schema |
| **Outputs** | GenericRecord with converted values |
| **Extensibility** | Custom converters registered per type pair |
| **Error Handling** | Conversion failures flagged for DLQ |

#### 6.2.13 Destination Writer (v2 Enhanced Loader)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Write batches to destination via DestinationAdapter |
| **Inputs** | `chan GenericBatch` (receive), DestinationAdapter |
| **Outputs** | `WriteResult` with success/failure counts |
| **Mechanism** | Calls DestinationAdapter.WriteBatch() |
| **Failure Handling** | Call rollback if supported, send batch to DLQ Writer |

#### 6.2.14 DLQ Writer

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Serialize failed records to disk |
| **Inputs** | Failed GenericRecords, error context |
| **Outputs** | JSON Lines file at configured path |
| **File Format** | One JSON object per line |
| **Concurrency** | Mutex-protected file writes |
| **Error Handling** | Log warning if DLQ write fails, continue migration |

#### 6.2.15 Batch Pool

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Manage reusable batch memory allocations |
| **Mechanism** | `sync.Pool` with pre-allocated slices |
| **Operations** | `Get()` returns empty batch, `Put()` clears and returns batch |
| **Memory Safety** | Clear all data before returning to pool |
| **v2 Enhancement** | Includes GenericRecord pooling |

#### 6.2.16 Reporter

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Generate progress output and summary reports |
| **Inputs** | Real-time metrics, final `MigrationResult` |
| **Outputs** | Stderr progress lines, JSON summary file |
| **Progress Format** | `[resource_name] rows: 50000 | 12500/sec | elapsed: 4s` |
| **Summary Format** | JSON with per-resource statistics |
| **v2 Enhancement** | Include adapter types and strategy used |

#### 6.2.17 PostgreSQL Source Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement SourceAdapter interface for PostgreSQL |
| **Connection** | `lib/pq` or `pgx` driver |
| **DiscoverResources** | Query information_schema.tables |
| **GetDependencies** | Query FK constraints |
| **StreamBatches** | Server-side cursor with FETCH FORWARD |
| **Capabilities** | HasSchema: true, HasDependencies: true, SupportsCursors: true |

#### 6.2.18 PostgreSQL Destination Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement DestinationAdapter interface for PostgreSQL |
| **Connection** | `lib/pq` or `pgx` driver |
| **WriteBatch** | Bulk INSERT or COPY protocol |
| **Capabilities** | SupportsTransactions: true, SupportsBulkInsert: true, SupportsUpsert: true |

#### 6.2.19 MySQL Source Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement SourceAdapter interface for MySQL |
| **Connection** | `go-sql-driver/mysql` |
| **DiscoverResources** | Query information_schema.tables |
| **GetDependencies** | Query FK constraints |
| **StreamBatches** | Streaming via unbuffered rows.Next() |
| **Capabilities** | HasSchema: true, HasDependencies: true, SupportsCursors: false |

#### 6.2.20 MySQL Destination Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement DestinationAdapter interface for MySQL |
| **Connection** | `go-sql-driver/mysql` |
| **WriteBatch** | Multi-row INSERT |
| **Capabilities** | SupportsTransactions: true, SupportsBulkInsert: true, SupportsUpsert: true |

#### 6.2.21 SQLite Source Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement SourceAdapter interface for SQLite |
| **Connection** | `modernc.org/sqlite` |
| **DiscoverResources** | Query sqlite_master |
| **GetDependencies** | Query pragma foreign_key_list |
| **StreamBatches** | Standard row iteration |
| **Capabilities** | HasSchema: true, HasDependencies: true, SupportsCursors: false |

#### 6.2.22 SQLite Destination Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement DestinationAdapter interface for SQLite |
| **Connection** | `modernc.org/sqlite` |
| **WriteBatch** | Batch INSERT with transaction |
| **Capabilities** | SupportsTransactions: true, SupportsBulkInsert: true |

#### 6.2.23 MongoDB Source Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement SourceAdapter interface for MongoDB |
| **Connection** | `go.mongodb.org/mongo-driver` |
| **DiscoverResources** | List collections |
| **GetResourceSchema** | Returns nil (schema-less) |
| **GetDependencies** | Returns empty (no FK) |
| **StreamBatches** | Cursor-based document streaming |
| **Capabilities** | HasSchema: false, HasDependencies: false, SupportsCursors: true |

#### 6.2.24 MongoDB Destination Adapter (v2)

| Attribute | Value |
|-----------|-------|
| **Responsibility** | Implement DestinationAdapter interface for MongoDB |
| **Connection** | `go.mongodb.org/mongo-driver` |
| **WriteBatch** | Bulk insert documents |
| **PrepareResource** | Create collection if not exists |
| **Capabilities** | SupportsTransactions: false, SupportsBulkInsert: true, SupportsSchemaCreation: true |

---

## 7. Inputs & Outputs

### 7.1 System Inputs

#### 7.1.1 Command-Line Arguments

| Input | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `--source` | String (DSN) | Yes | - | Source database connection string |
| `--dest` | String (DSN) | Yes (migrate) | - | Destination database connection string |
| `--config` | String (Path) | No | `./synq_config.yaml` | Configuration file path |
| `--batch-size` | Integer | No | 5000 | Rows per batch |
| `--workers` | Integer | No | 4 | Parallel worker count |
| `--output` | String (Path) | No | `./migration_report.json` | Summary report output path |
| `--dlq-path` | String (Path) | No | `./failures.jsonl` | Dead letter queue file path |
| `--log-level` | String | No | `info` | Logging verbosity (debug/info/warn/error) |
| `--quiet` | Boolean | No | false | Suppress progress output |
| `--allow-insecure` | Boolean | No | false | Allow non-TLS connections |
| `--strategy` | String | No | auto | Dependency resolution strategy (v2) |

#### 7.1.2 Configuration File (YAML v2)

```yaml
version: "2.0"

# v1 compatibility: source/dest can still be in config
source: "postgres://user:pass@localhost:5432/source"
destination: "mysql://user:pass@localhost:3306/dest"

settings:
  batch_size: 5000
  workers: 4
  error_threshold: 0.05
  timezone: "UTC"

# NEW: Strategy selection
strategies:
  dependency: "topological"    # topological | alphabetical | explicit | none | parallel
  type_mapping: "auto"         # auto | strict | permissive
  
# NEW: Explicit resource ordering (when dependency: explicit)
resource_order:
  - "customers"
  - "products"
  - "orders"
  - "order_items"

resources:
  include: []
  exclude:
    - "audit_logs"
    - "temp_*"

# Existing mappings (unchanged, "table" accepted for backwards compat)
mappings:
  - resource: "users"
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

# NEW: Cross-system type overrides
type_overrides:
  - source_system: "postgres"
    target_system: "mysql"
    mappings:
      - source_type: "JSONB"
        target_type: "LONGTEXT"
  - source_system: "mongodb"
    target_system: "mysql"
    mappings:
      - source_type: "ObjectId"
        target_type: "CHAR(24)"

# NEW: Adapter-specific options
adapter_options:
  postgres:
    cursor_name: "synq_cursor"
    fetch_size: 5000
  mongodb:
    read_preference: "secondaryPreferred"
    flatten_documents: false
  mysql:
    bulk_insert_size: 1000
```

#### 7.1.3 Environment Variables

| Variable | Purpose | Overrides |
| --- | --- | --- |
| `SYNQ_SOURCE_DSN` | Source connection string | `--source` |
| `SYNQ_DEST_DSN` | Destination connection string | `--dest` |
| `SYNQ_LOG_LEVEL` | Logging verbosity | `--log-level` |

#### 7.1.4 Database Inputs

| Input | Source | Description |
| --- | --- | --- |
| Schema metadata | Source adapter | Resource names, column definitions, dependencies |
| Row/Document data | Source adapter | Actual data to migrate |

### 7.2 System Outputs

#### 7.2.1 Console Output (Stderr)

Progress Display (when not using `--quiet`)

```
[2024-01-15 10:30:01] INFO  Starting migration: source=postgres://...@localhost:5432/source dest=mysql://...@localhost:3306/dest
[2024-01-15 10:30:01] INFO  Source adapter: postgres | Destination adapter: mysql
[2024-01-15 10:30:01] INFO  Dependency strategy: topological (auto-selected)
[2024-01-15 10:30:01] INFO  Resolved resource order: customers -> products -> orders -> order_items
[2024-01-15 10:30:01] INFO  [customers] Starting migration
[2024-01-15 10:30:05] INFO  [customers] 25000 rows | 6250/sec | elapsed: 4s
[2024-01-15 10:30:09] INFO  [customers] Completed: 50000 rows in 8s
[2024-01-15 10:30:09] INFO  [products] Starting migration
...
[2024-01-15 10:35:00] INFO  Migration completed: 4 resources, 500000 rows, 12 failures, 5m elapsed
```

Error Output:

```
[2024-01-15 10:30:01] ERROR Connection failed: source database unreachable: dial tcp 127.0.0.1:5432: connect: connection refused
[2024-01-15 10:30:01] ERROR Remediation: Verify source database is running and accessible from this host
```

#### 7.2.2 Summary Report (JSON v2)

File: `migration_report.json`

```json
{
  "version": "2.0",
  "status": "completed_with_errors",
  "started_at": "2024-01-15T10:30:01Z",
  "completed_at": "2024-01-15T10:35:00Z",
  "duration_seconds": 299,
  "source": {
    "dsn": "postgres://localhost:5432/source",
    "adapter": "postgres",
    "capabilities": {
      "has_schema": true,
      "has_dependencies": true
    }
  },
  "destination": {
    "dsn": "mysql://localhost:3306/dest",
    "adapter": "mysql",
    "capabilities": {
      "supports_transactions": true,
      "supports_bulk_insert": true
    }
  },
  "strategies": {
    "dependency": "topological",
    "type_mapping": "auto"
  },
  "resources": [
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
{"timestamp":"2024-01-15T10:32:15Z","resource":"orders","record_id":"15234","data":{"id":15234,"customer_id":99999,"total":"invalid"},"error":"type conversion failed: cannot convert 'invalid' to DECIMAL(10,2)","field":"total"}
{"timestamp":"2024-01-15T10:32:16Z","resource":"orders","record_id":"15890","data":{"id":15890,"customer_id":88888,"total":100.50},"error":"foreign key violation: customer_id 88888 does not exist in customers","field":"customer_id"}
```

#### 7.2.4 Audit Report (JSON)

File: `audit_report.json` (audit mode only)

JSON

```
{
  "scanned_at": "2024-01-15T10:30:00Z",
  "source": "postgres://localhost:5432/source",
  "adapter": "postgres",
  "resources_scanned": 15,
  "rows_scanned": 500000,
  "findings": [
    {
      "resource": "customers",
      "column": "email",
      "pattern": "email",
      "occurrences": 50000,
      "sample_format": "***@***.com"
    },
    {
      "resource": "customers",
      "column": "phone",
      "pattern": "phone_us",
      "occurrences": 48500,
      "sample_format": "(XXX) XXX-XXXX"
    },
    {
      "resource": "payments",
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

#### 7.2.5 Adapter List Output

text

```
$ synq adapters

Available Adapters:

  SCHEME        NAME          ROLES
  postgres://   PostgreSQL    source, destination
  mysql://      MySQL         source, destination
  sqlite://     SQLite        source, destination
  mongodb://    MongoDB       source, destination
```

#### 7.2.6 Adapter Info Output

text

```
$ synq adapters info mongodb

MongoDB Adapter
---------------
Roles: source, destination

Source Capabilities:
  - Schema Discovery: No (schema-less)
  - Dependency Detection: No
  - Cursor Support: Yes
  - Parallel Read: Yes

Destination Capabilities:
  - Requires Schema: No
  - Transactions: No (single-document only)
  - Bulk Insert: Yes
  - Upsert: Yes
  - Schema Creation: Yes

Connection String Format:
  mongodb://[user:pass@]host[:port]/database

Adapter-Specific Options:
  - read_preference: primary | secondary | secondaryPreferred
  - flatten_documents: true | false
  - id_field: _id | id | <custom>
```

#### 7.2.7 Validate Output

text

```
$ synq validate --source postgres://... --dest mongodb://...

Source Validation:
  ✓ Connection successful
  ✓ 15 resources discovered
  ✓ Schema available for all resources

Destination Validation:
  ✓ Connection successful
  ✓ Write permissions confirmed

Pipeline Configuration:
  - Dependency Strategy: topological (source has FK metadata)
  - Type Mapping: auto

Compatibility Analysis:
  ⚠ Destination does not support transactions; batch failures will be partial
  ⚠ 3 columns use ARRAY type which requires flattening

Ready to migrate.
```

#### 7.2.8 Exit Codes

| Code | Meaning | Condition |
| --- | --- | --- |
| 0 | Success | All rows migrated successfully |
| 0 | Success with warnings | Rows migrated, some in DLQ, below threshold |
| 1 | Configuration error | Invalid CLI args, missing config, parse error |
| 2 | Connection error | Cannot connect to source or destination |
| 3 | Migration failed | Error threshold exceeded |
| 4 | Dependency error | Circular FK dependency detected |
| 5 | Schema error | Incompatible schemas, missing resources |
| 6 | Adapter error | Unknown adapter scheme, adapter initialization failure (v2) |

* * * * *

8\. Constraints & Limitations
-----------------------------

### 8.1 Scope Constraints (Explicitly Out of Scope)

| Constraint | Rationale |
| --- | --- |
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
| No checkpoint/resume | Network failure requires restart | Use smaller resource subsets; implement in future version |
| In-memory batches | Row size × batch size must fit in RAM | Reduce batch size for wide tables |
| Sequential resource migration (default) | Resources migrated one at a time | Correct for FK ordering; parallel strategy available for independent resources |
| Go's garbage collector | May cause latency spikes under memory pressure | Tuned via GOGC; acceptable for batch workloads |

### 8.3 Data Constraints

| Constraint | Impact |
| --- | --- |
| Maximum row/document size | Records >1MB may cause performance degradation |
| Maximum column/field count | Tested up to 200 columns; beyond may have performance impact |
| Maximum resource count | Tested up to 500 resources; dependency graph scales O(V+E) |
| Character encoding | Assumes UTF-8; other encodings may cause issues |
| Timezone handling | All timestamps converted to UTC; original timezone lost |
| Nested document depth (v2) | Documents nested >10 levels may cause stack issues in flattening |

### 8.4 Security Constraints

| Constraint | Impact |
| --- | --- |
| No encryption for DLQ | Failed rows written as plaintext JSON; user must secure file |
| No credential vault integration | DSN contains plaintext password; use environment variables |
| No audit logging | No immutable record of who ran what migration |
| No role-based access control | Anyone with binary access can migrate |

### 8.5 Adapter-Specific Constraints (v2)

| Adapter | Constraint |
| --- | --- |
| MongoDB | No multi-document transactions in v2.0 |
| MongoDB | Nested arrays flattened to JSON strings |
| SQLite | File locking may prevent concurrent access |
| SQLite | No network protocol; file path only |

* * * * *

9\. MVP Definition (v1 - Completed)
-----------------------------------

### 9.1 MVP Scope Statement

The Minimum Viable Product demonstrates end-to-end data migration from PostgreSQL to MySQL with automatic FK ordering, in-memory streaming, and basic failure isolation.

### 9.2 MVP Features (Completed)

| Feature | Status |
| --- | --- |
| PostgreSQL Source Adapter | ✓ Complete |
| MySQL Destination Adapter | ✓ Complete |
| CLI with `migrate` command | ✓ Complete |
| Batch Streaming Pipeline | ✓ Complete |
| Topological Sort | ✓ Complete |
| Basic Type Mapping | ✓ Complete |
| Transaction Batching | ✓ Complete |
| Dead Letter Queue | ✓ Complete |
| Basic Progress Output | ✓ Complete |
| Exit Codes | ✓ Complete |

### 9.3 Post-MVP Features (v1 - Completed)

| Feature | Status |
| --- | --- |
| Transformations (lowercase, mask, etc.) | ✓ Complete |
| Audit mode | ✓ Complete |
| YAML configuration file | ✓ Complete |
| Worker pool | ✓ Complete |
| TLS enforcement | ✓ Complete |
| JSON summary report | ✓ Complete |
| ETA calculation | ✓ Complete |
| `--quiet` flag | ✓ Complete |

* * * * *

10\. v1 Implementation Phases (Completed)
-----------------------------------------

### Phase 0: Project Bootstrap ✓

### Phase 1: Database Connectivity ✓

### Phase 2: Core Pipeline ✓

### Phase 3: Dependency Resolution ✓

### Phase 4: Failure Isolation ✓

### Phase 5: CLI & Configuration ✓

### Phase 6: Transformations ✓

### Phase 7: Observability ✓

### Phase 8: Testing & Polish ✓

### Phase 9: Audit Mode ✓

* * * * *

11\. v2 Implementation Phases
-----------------------------

### Phase 10: Interface Segregation Foundation (Days 41-45)

Objective: Define and implement the core `SourceAdapter` and `DestinationAdapter` interfaces as the foundation for all future adapters.

Deliverables:

-   Define `SourceAdapter` interface in `internal/adapter/source.go`:

    -   `Connect(ctx context.Context, config AdapterConfig) error`
    -   `Close() error`
    -   `DiscoverResources(ctx context.Context) ([]Resource, error)`
    -   `GetResourceSchema(ctx context.Context, resource string) (*Schema, error)`
    -   `GetDependencies(ctx context.Context) ([]Dependency, error)`
    -   `StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan GenericBatch, error)`
    -   `Capabilities() SourceCapabilities`
-   Define `DestinationAdapter` interface in `internal/adapter/destination.go`:

    -   `Connect(ctx context.Context, config AdapterConfig) error`
    -   `Close() error`
    -   `ValidateResource(ctx context.Context, resource string, schema *Schema) error`
    -   `PrepareResource(ctx context.Context, resource string, schema *Schema) error`
    -   `WriteBatch(ctx context.Context, batch GenericBatch) (*WriteResult, error)`
    -   `Commit(ctx context.Context) error`
    -   `Capabilities() DestinationCapabilities`
-   Define `SourceCapabilities` struct with boolean flags:

    -   `HasSchema bool`
    -   `HasDependencies bool`
    -   `SupportsCursors bool`
    -   `SupportsParallelRead bool`
    -   `SupportsFilters bool`
    -   `StreamsOrdered bool`
-   Define `DestinationCapabilities` struct with boolean flags:

    -   `RequiresSchema bool`
    -   `SupportsTransactions bool`
    -   `SupportsBulkInsert bool`
    -   `SupportsUpsert bool`
    -   `SupportsSchemaCreation bool`
    -   `SupportsIdempotent bool`
-   Define `Resource` struct (name, type, metadata)

-   Define `Dependency` struct (from, to, type)

-   Define `Schema` struct (resource name, fields, constraints)

-   Define `AdapterConfig` struct (DSN, options map)

-   Define `WriteResult` struct (written, failed, errors)

-   Create interface documentation with usage examples

-   Unit tests for interface compliance checking

Verification:

-   All interface definitions compile
-   Interface documentation generated via `go doc`
-   Placeholder implementations satisfy interfaces
-   Existing `DBAdapter` remains functional (no changes to v1 code yet)

* * * * *

### Phase 11: GenericRecord & Universal Batch Design (Days 46-50)

Objective: Implement the universal data representation that serves as the hub between all adapters.

Deliverables:

-   Define `GenericRecord` struct in `internal/types/record.go`:

    -   `ID string` --- unique identifier within resource
    -   `Resource string` --- source resource name
    -   `Data map[string]any` --- key-value field data
    -   `RawBytes []byte` --- optional raw representation
    -   `Metadata RecordMeta` --- source-specific metadata
    -   `Schema *SchemaHint` --- optional schema information
-   Define `RecordMeta` struct:

    -   `SourceTimestamp time.Time`
    -   `Version int64`
    -   `Partition string`
    -   `Offset int64`
    -   `Custom map[string]string`
-   Define `SchemaHint` struct for optional type hints:

    -   `Fields map[string]FieldType`
-   Define `GenericBatch` struct in `internal/types/batch.go`:

    -   `BatchID string`
    -   `Resource string`
    -   `Records []GenericRecord`
    -   `SourceMeta SourceMetadata`
    -   `Errors []RecordError`
-   Implement `sync.Pool` based `BatchPool` for GenericBatch recycling

-   Implement `RecordPool` for GenericRecord recycling

-   Implement serialization methods:

    -   `MarshalJSON() ([]byte, error)`
    -   `UnmarshalJSON([]byte) error`
-   Implement `Clone()` method for safe batch copying

-   Benchmark: compare memory usage vs v1 Batch struct

-   Unit tests for serialization round-trips

-   Unit tests for pool recycling correctness

Verification:

-   GenericRecord can represent SQL row, JSON document, and CSV line
-   Memory overhead <15% compared to specialized v1 Batch
-   Pool correctly clears data before returning to pool
-   Serialization preserves all field types including time.Time, []byte

* * * * *

### Phase 12: Adapter Capability System (Days 51-54)

Objective: Implement the capability declaration and query system that enables dynamic pipeline configuration.

Deliverables:

-   Implement `CapabilityMatcher` in `internal/adapter/capabilities.go`:

    -   `MatchCapabilities(source SourceCapabilities, dest DestinationCapabilities) CompatibilityReport`
    -   `RequiresDependencyResolution(source SourceCapabilities) bool`
    -   `SupportsTransactionalWrites(dest DestinationCapabilities) bool`
-   Implement `CompatibilityReport` struct:

    -   `Compatible bool`
    -   `Warnings []string`
    -   `Errors []string`
    -   `SuggestedStrategy string`
-   Implement `PipelineConfigurator` in `internal/pipeline/configurator.go`:

    -   `Configure(source SourceCapabilities, dest DestinationCapabilities, userConfig Config) PipelineConfig`
    -   Logic to skip dependency resolution if `!source.HasDependencies`
    -   Logic to enable parallel resource processing if `source.SupportsParallelRead && !source.HasDependencies`
    -   Logic to wrap writes in transactions if `dest.SupportsTransactions`
-   Implement `PipelineConfig` struct:

    -   `DependencyStrategy string`
    -   `UseTransactions bool`
    -   `ParallelResources bool`
    -   `BatchSize int`
    -   `Workers int`
-   Unit tests for all capability combinations

-   Documentation of capability semantics

-   Table of capability → behavior mappings

Verification:

-   PipelineConfigurator correctly disables FK sort for non-SQL sources
-   PipelineConfigurator enables transactions only when supported
-   All 2^N capability combinations tested for edge cases
-   CompatibilityReport identifies issues between incompatible adapters

* * * * *

### Phase 13: Pluggable Strategy Framework (Days 55-60)

**Objective:** Extract dependency resolution into a pluggable strategy system that can be disabled or swapped.

**Deliverables:**

- [ ] Define `DependencyStrategy` interface:
      - Name() string
      - RequiresMetadata() bool
      - Resolve(resources []Resource, deps []Dependency) ([]string, error)
      - Validate(resources []Resource, deps []Dependency) error

- [ ] Implement `TopologicalSortStrategy` (migrate existing Kahn's algorithm code)
- [ ] Implement `AlphabeticalStrategy` (simple sort by name)
- [ ] Implement `ExplicitOrderStrategy` (user-provided order from config)
- [ ] Implement `NoOrderStrategy` (pass-through, no reordering)
- [ ] Implement `ParallelStrategy` (enables concurrent resource migration)

- [ ] Define `StrategyRegistry`:
      - dependencyStrategies map[string]DependencyStrategy
      - typeMappingStrategies map[string]TypeMappingStrategy

- [ ] Implement strategy selection logic in Orchestrator
- [ ] Configuration support for strategy selection
- [ ] Unit tests for each strategy implementation
- [ ] Integration test: NoSQL source skips topological sort

**Verification:**
- TopologicalSortStrategy produces identical results to v1 implementation
- AlphabeticalStrategy correctly orders resources A-Z
- ExplicitOrderStrategy respects user-defined order
- NoOrderStrategy returns resources in discovery order
- Orchestrator correctly selects strategy based on capabilities

---

### Phase 14: Adapter Registry & Factory Pattern (Days 61-65)

**Objective:** Implement the central registry that manages adapter discovery and instantiation.

**Deliverables:**

- [ ] Define `AdapterRegistry` struct:
      - sources map[string]SourceAdapterFactory
      - destinations map[string]DestinationAdapterFactory
      - mu sync.RWMutex

- [ ] Define factory function types:
      - SourceAdapterFactory func(config AdapterConfig) (SourceAdapter, error)
      - DestinationAdapterFactory func(config AdapterConfig) (DestinationAdapter, error)

- [ ] Implement RegisterSource(scheme string, factory SourceAdapterFactory)
- [ ] Implement RegisterDestination(scheme string, factory DestinationAdapterFactory)
- [ ] Implement GetSource(dsn string) (SourceAdapter, error) with DSN parsing
- [ ] Implement GetDestination(dsn string) (DestinationAdapter, error) with DSN parsing
- [ ] Implement ListSources() []AdapterInfo
- [ ] Implement ListDestinations() []AdapterInfo

- [ ] Create `AdapterInfo` struct for CLI listing:
      - Scheme string
      - Name string
      - Description string
      - Roles []string (e.g., ["source", "destination"])

- [ ] Implement DSN parsing utility for scheme extraction
- [ ] Implement global default registry with init-time registration
- [ ] Unit tests for registration and retrieval
- [ ] Unit tests for DSN parsing edge cases

**Verification:**
- Adapters registered at init time are discoverable
- DSN scheme correctly routes to appropriate factory
- Unknown scheme produces clear error message
- `synq adapters` command lists all registered adapters

---

### Phase 15: PostgreSQL Adapter Refactoring — SourceAdapter (Days 66-72)

**Objective:** Refactor existing PostgreSQL adapter to implement the new `SourceAdapter` interface while maintaining all v1 functionality.

**Deliverables:**

- [ ] Create `internal/adapter/postgres/source.go`
- [ ] Implement `SourceAdapter` interface:
      - [ ] Connect() — migrate existing connection logic
      - [ ] Close() — migrate existing cleanup logic
      - [ ] DiscoverResources() — migrate GetTables() logic
      - [ ] GetResourceSchema() — migrate GetColumns() logic
      - [ ] GetDependencies() — migrate GetForeignKeys() logic
      - [ ] StreamBatches() — migrate cursor-based streaming logic
      - [ ] Capabilities() — return PostgreSQL-specific capabilities

- [ ] Convert internal row representation to GenericRecord
- [ ] Convert batch representation to GenericBatch
- [ ] Implement PostgresSourceCapabilities:
      - HasSchema: true
      - HasDependencies: true
      - SupportsCursors: true
      - SupportsParallelRead: false (single cursor for v2.0)
      - SupportsFilters: true
      - StreamsOrdered: true

- [ ] Register PostgreSQL source adapter with registry
- [ ] Preserve all existing PostgreSQL-specific type handling
- [ ] Unit tests for new interface methods
- [ ] CRITICAL: Regression tests against v1 behavior

**Verification:**
- All existing PostgreSQL unit tests pass
- New interface methods work correctly
- GenericRecord contains equivalent data to v1 rows
- No performance regression >10%

---

### Phase 16: MySQL Adapter Refactoring — DestinationAdapter (Days 73-79)

**Objective:** Refactor existing MySQL adapter to implement the new `DestinationAdapter` interface while maintaining all v1 functionality.

**Deliverables:**

- [ ] Create `internal/adapter/mysql/destination.go`
- [ ] Implement `DestinationAdapter` interface:
      - [ ] Connect() — migrate existing connection logic
      - [ ] Close() — migrate existing cleanup logic
      - [ ] ValidateResource() — migrate table existence check
      - [ ] PrepareResource() — no-op for v2.0 (schema pre-created)
      - [ ] WriteBatch() — migrate bulk INSERT logic, accept GenericBatch
      - [ ] Commit() — migrate transaction commit logic
      - [ ] Capabilities() — return MySQL-specific capabilities

- [ ] Implement GenericBatch to MySQL INSERT conversion
- [ ] Implement MySQLDestinationCapabilities:
      - RequiresSchema: true
      - SupportsTransactions: true
      - SupportsBulkInsert: true
      - SupportsUpsert: true (ON DUPLICATE KEY UPDATE)
      - SupportsSchemaCreation: false (v2.0)
      - SupportsIdempotent: false

- [ ] Register MySQL destination adapter with registry
- [ ] Preserve all existing MySQL-specific type handling
- [ ] Unit tests for new interface methods
- [ ] CRITICAL: Regression tests against v1 behavior

**Verification:**
- All existing MySQL unit tests pass
- New interface methods work correctly
- GenericBatch correctly converts to INSERT statements
- No performance regression >10%

---

### Phase 17: Universal Pipeline Integration (Days 80-86)

**Objective:** Rewire the Orchestrator and pipeline to use the new adapter interfaces and GenericBatch flow.

**Deliverables:**

- [ ] Refactor Orchestrator to use AdapterRegistry:
      - [ ] Parse DSN to determine adapter type
      - [ ] Instantiate via registry factory
      - [ ] Query capabilities before pipeline setup

- [ ] Refactor Fetcher to call SourceAdapter.StreamBatches()
- [ ] Refactor Loader to call DestinationAdapter.WriteBatch()
- [ ] Update pipeline channels to use chan GenericBatch
- [ ] Integrate PipelineConfigurator for capability-based setup
- [ ] Integrate StrategySelector for dependency resolution

- [ ] Implement pipeline stage: SourceStreamer
      - Wraps SourceAdapter, manages batching
  
- [ ] Implement pipeline stage: DestinationWriter
      - Wraps DestinationAdapter, manages commits

- [ ] Update DLQ Writer to accept GenericRecord
- [ ] Update Reporter to work with GenericBatch metrics

- [ ] CRITICAL: End-to-end regression test: PG to MySQL with new pipeline
- [ ] Performance benchmark: compare v1 vs v2 pipeline throughput

**Verification:**
- PG to MySQL migration produces identical results to v1
- All v1 integration tests pass with new pipeline
- Throughput within 10% of v1 baseline
- Memory usage within 15% of v1 baseline

---

### Phase 18: Comprehensive Regression Test Suite (Days 87-92)

**Objective:** Establish comprehensive regression testing to ensure v1 compatibility throughout remaining v2 development.

**Deliverables:**

- [ ] Create test/regression/ directory with v1 scenario tests
- [ ] Implement fixture: 10-table schema with FK chain
- [ ] Implement fixture: 100K rows with mixed types
- [ ] Implement fixture: Poison rows for DLQ testing
- [ ] Implement fixture: All supported type mappings

- [ ] Regression test: FK ordering matches v1
- [ ] Regression test: Row counts match v1
- [ ] Regression test: DLQ format matches v1
- [ ] Regression test: Exit codes match v1
- [ ] Regression test: Summary report schema matches v1
- [ ] Regression test: Transformation behavior matches v1
- [ ] Regression test: Error messages match v1 patterns

- [ ] Performance regression test: throughput
- [ ] Performance regression test: memory stability
- [ ] Performance regression test: startup time

- [ ] CI integration: regression suite runs on every PR
- [ ] Golden file testing for deterministic outputs

**Verification:**
- All regression tests pass
- CI blocks merge on regression failure
- Less than 5 minute execution time for full regression suite

---

### Phase 19: Bidirectional PostgreSQL — DestinationAdapter (Days 93-98)

**Objective:** Extend PostgreSQL adapter to also function as a destination, enabling MySQL to PostgreSQL and PostgreSQL to PostgreSQL migrations.

**Deliverables:**

- [ ] Create `internal/adapter/postgres/destination.go`
- [ ] Implement DestinationAdapter interface for PostgreSQL:
      - [ ] Connect() — reuse existing connection logic
      - [ ] Close() — reuse existing cleanup logic
      - [ ] ValidateResource() — table existence check
      - [ ] PrepareResource() — no-op for v2.0
      - [ ] WriteBatch() — bulk INSERT with COPY protocol option
      - [ ] Commit() — transaction commit
      - [ ] Capabilities() — PostgreSQL destination capabilities

- [ ] Implement GenericBatch to PostgreSQL INSERT conversion
- [ ] Implement PostgresDestinationCapabilities:
      - RequiresSchema: true
      - SupportsTransactions: true
      - SupportsBulkInsert: true
      - SupportsUpsert: true (ON CONFLICT DO UPDATE)
      - SupportsSchemaCreation: false
      - SupportsIdempotent: true (with upsert)

- [ ] Register PostgreSQL destination adapter with registry
- [ ] Integration test: PostgreSQL to PostgreSQL
- [ ] Integration test: MySQL to PostgreSQL (requires Phase 20)

**Verification:**
- PostgreSQL destination writes correct data
- Transaction semantics maintained
- Bulk insert performance comparable to MySQL destination

---

### Phase 20: Bidirectional MySQL — SourceAdapter (Days 99-104)

**Objective:** Extend MySQL adapter to also function as a source, enabling MySQL to PostgreSQL and MySQL to MySQL migrations.

**Deliverables:**

- [ ] Create `internal/adapter/mysql/source.go`
- [ ] Implement SourceAdapter interface for MySQL:
      - [ ] Connect() — reuse existing connection logic
      - [ ] Close() — reuse existing cleanup logic
      - [ ] DiscoverResources() — query information_schema
      - [ ] GetResourceSchema() — query column metadata
      - [ ] GetDependencies() — query FK constraints
      - [ ] StreamBatches() — streaming via rows.Next() with unbuffered connection
      - [ ] Capabilities() — MySQL source capabilities

- [ ] Implement MySQLSourceCapabilities:
      - HasSchema: true
      - HasDependencies: true
      - SupportsCursors: false (client-side iteration)
      - SupportsParallelRead: false
      - SupportsFilters: true
      - StreamsOrdered: true

- [ ] Register MySQL source adapter with registry
- [ ] Handle MySQL-specific type conversion to GenericRecord
- [ ] Integration test: MySQL to MySQL
- [ ] Integration test: MySQL to PostgreSQL

**Verification:**
- MySQL source correctly streams all data types
- FK dependencies correctly extracted
- All four SQL migration paths work: PG to PG, PG to MySQL, MySQL to PG, MySQL to MySQL

---

### Phase 21: Universal Type Mapping System (Days 105-112)

**Objective:** Implement a flexible, extensible type mapping system that handles conversion between any supported database systems.

**Deliverables:**

- [ ] Define TypeMappingStrategy interface:
      - Name() string
      - SupportsMapping(source, target string) bool
      - MapType(sourceType string, targetSystem string) (string, error)
      - ConvertValue(value any, sourceType, targetType string) (any, error)

- [ ] Implement AutoTypeMapper — automatic best-effort mapping
- [ ] Implement StrictTypeMapper — fails on any ambiguous mapping
- [ ] Implement PermissiveTypeMapper — converts everything to strings on failure

- [ ] Create type mapping registry:
      - mappings map[string]map[string]TypeConverter (keyed by [source][target])

- [ ] Implement core type converters:
      - [ ] PostgreSQL to MySQL (migrate from v1)
      - [ ] MySQL to PostgreSQL (new)
      - [ ] PostgreSQL to PostgreSQL (identity with edge cases)
      - [ ] MySQL to MySQL (identity with edge cases)

- [ ] Implement value conversion for:
      - [ ] Numeric types (precision handling)
      - [ ] Temporal types (timezone handling)
      - [ ] Boolean types (representation differences)
      - [ ] JSON types (JSONB to JSON to TEXT)
      - [ ] UUID types (native to string)
      - [ ] Binary types (BYTEA to BLOB)

- [ ] Configuration support for type overrides
- [ ] Unit tests for all type conversion paths
- [ ] Integration tests for cross-system type preservation

**Verification:**
- All v1 type mappings preserved
- New mapping paths produce expected results
- Type override configuration works correctly
- Conversion failures route to DLQ

---

### Phase 22: SQLite Adapter — Full Implementation (Days 113-120)

**Objective:** Implement SQLite as the first non-PG/MySQL adapter to validate the universal architecture.

**Deliverables:**

- [ ] Create `internal/adapter/sqlite/` package
- [ ] Implement SQLiteSourceAdapter:
      - [ ] Connect() — open SQLite file
      - [ ] DiscoverResources() — query sqlite_master
      - [ ] GetResourceSchema() — query pragma table_info
      - [ ] GetDependencies() — query pragma foreign_key_list
      - [ ] StreamBatches() — standard row iteration
      - [ ] Capabilities() — SQLite source capabilities

- [ ] Implement SQLiteDestinationAdapter:
      - [ ] Connect() — open SQLite file
      - [ ] ValidateResource() — table existence check
      - [ ] WriteBatch() — batch INSERT with transaction
      - [ ] Commit() — transaction commit
      - [ ] Capabilities() — SQLite destination capabilities

- [ ] Implement type mappings:
      - [ ] SQLite to PostgreSQL
      - [ ] SQLite to MySQL
      - [ ] PostgreSQL to SQLite
      - [ ] MySQL to SQLite

- [ ] Handle SQLite type affinity (TEXT, NUMERIC, INTEGER, REAL, BLOB)
- [ ] Handle NULL/empty database edge cases
- [ ] Register SQLite adapters with registry

- [ ] Integration tests for all SQLite migration paths
- [ ] Performance benchmark: 1M rows via SQLite

**Verification:**
- SQLite adapter works as source to PG and MySQL
- SQLite adapter works as destination from PG and MySQL
- SQLite to SQLite migration works
- Type conversions produce expected results
- Performance acceptable for embedded database

---

### Phase 23: MongoDB Adapter — NoSQL Proof (Days 121-130)

**Objective:** Implement MongoDB adapter to prove the architecture handles schema-less, document-based sources and destinations.

**Deliverables:**

- [ ] Create `internal/adapter/mongodb/` package
- [ ] Implement MongoDBSourceAdapter:
      - [ ] Connect() — MongoDB client connection
      - [ ] DiscoverResources() — list collections
      - [ ] GetResourceSchema() — return nil (schema-less)
      - [ ] GetDependencies() — return empty (no FK in MongoDB)
      - [ ] StreamBatches() — cursor-based document streaming
      - [ ] Capabilities():
            - HasSchema: false
            - HasDependencies: false
            - SupportsCursors: true
            - SupportsParallelRead: true (shard-aware)
            - SupportsFilters: true
            - StreamsOrdered: false (unordered by default)

- [ ] Implement MongoDBDestinationAdapter:
      - [ ] Connect() — MongoDB client connection
      - [ ] ValidateResource() — collection existence (or create)
      - [ ] PrepareResource() — create collection if not exists
      - [ ] WriteBatch() — bulk insert documents
      - [ ] Commit() — no-op (auto-commit)
      - [ ] Capabilities():
            - RequiresSchema: false
            - SupportsTransactions: false (v2.0: no multi-doc txn)
            - SupportsBulkInsert: true
            - SupportsUpsert: true
            - SupportsSchemaCreation: true
            - SupportsIdempotent: true

- [ ] Implement BSON to GenericRecord conversion
- [ ] Handle ObjectId, Date, Binary, and other BSON types
- [ ] Implement type mappings:
      - [ ] MongoDB to PostgreSQL (document to JSONB column or flattened)
      - [ ] MongoDB to MySQL (document to JSON column or flattened)
      - [ ] PostgreSQL to MongoDB (row to document)
      - [ ] MySQL to MongoDB (row to document)

- [ ] Configuration options:
      - flatten_documents: true/false
      - id_field: "_id" | "id" | custom
      - read_preference

- [ ] CRITICAL: Verify dependency strategy bypass for MongoDB source
- [ ] Integration tests: MongoDB to PostgreSQL
- [ ] Integration tests: MongoDB to MySQL
- [ ] Integration tests: MongoDB to MongoDB

**Verification:**
- MongoDB source works without FK resolution
- NoOrderStrategy or AlphabeticalStrategy applied automatically
- BSON types correctly converted to SQL equivalents
- SQL rows correctly converted to MongoDB documents
- Nested documents handled appropriately

---

### Phase 24: CLI Enhancement for Multi-Adapter Support (Days 131-138)

**Objective:** Enhance CLI to support the multi-adapter architecture with adapter listing, validation, and dynamic help.

**Deliverables:**

- [ ] Add `synq adapters` subcommand:
      Output example:
      Available Adapters:
        postgres://    PostgreSQL       [source, destination]
        mysql://       MySQL            [source, destination]
        sqlite://      SQLite           [source, destination]
        mongodb://     MongoDB          [source, destination]

- [ ] Add `synq adapters info <scheme>` for detailed adapter info:
      Output example:
      MongoDB Adapter
      ---------------
      Roles: source, destination
      
      Source Capabilities:
        - Schema Discovery: No
        - Dependency Detection: No
        - Cursor Support: Yes
        - Parallel Read: Yes
      
      Destination Capabilities:
        - Requires Schema: No
        - Transactions: No
        - Bulk Insert: Yes
        - Upsert: Yes
      
      Connection String Format:
        mongodb://[user:pass@]host[:port]/database
      
      Adapter-Specific Options:
        - read_preference: primary | secondary | secondaryPreferred
        - flatten_documents: true | false

- [ ] Enhance `synq migrate --help` with dynamic adapter examples
- [ ] Add `--strategy` flag for explicit strategy selection
- [ ] Add `synq validate` subcommand for pre-flight checks:
      Output example:
      Source Validation:
        [check] Connection successful
        [check] 15 resources discovered
        [check] Schema available for all resources
      
      Destination Validation:
        [check] Connection successful
        [check] Write permissions confirmed
      
      Pipeline Configuration:
        - Dependency Strategy: alphabetical (source lacks FK metadata: false)
        - Type Mapping: auto
      
      Warnings:
        [warn] Source has FK dependencies but destination does not support them

- [ ] Add `synq dry-run` subcommand for simulation
- [ ] Update all help text for v2 features
- [ ] Add shell completion for adapter schemes

**Verification:**
- `synq adapters` lists all registered adapters
- `synq validate` correctly identifies compatibility issues
- `--strategy` flag correctly overrides automatic selection
- Help text is accurate and complete

---

### Phase 25: Developer SDK & Adapter Template (Days 139-145)

**Objective:** Create documentation and tooling to enable third-party adapter development.

**Deliverables:**

- [ ] Create `docs/adapter-development.md`:
      - Interface specifications
      - Capability declaration guidelines
      - Type mapping registration
      - Testing requirements
      - Certification checklist

- [ ] Create `internal/adapter/template/` with scaffold:
      - source.go.tmpl
      - destination.go.tmpl
      - types.go.tmpl
      - adapter_test.go.tmpl

- [ ] Add `synq adapter init <name>` command:
      Output example:
      Created adapter scaffold in ./redis-adapter/
        redis-adapter/
        |-- source.go
        |-- destination.go
        |-- types.go
        |-- config.go
        |-- adapter_test.go

- [ ] Create AdapterTestSuite for standardized testing:
      - Connection lifecycle tests
      - Resource discovery tests
      - Batch streaming tests
      - Write verification tests

- [ ] Document registration process for external adapters
- [ ] Create example: Redis adapter (external package)

**Verification:**
- `synq adapter init` produces compilable code
- Template adapter passes AdapterTestSuite
- External adapter can be registered and used
- Documentation enables independent implementation

---

### Phase 26: Performance Optimization Pass (Days 146-152)

**Objective:** Optimize the universal pipeline to meet or exceed v1 performance targets.

**Deliverables:**

- [ ] Profile GenericRecord allocation patterns
- [ ] Optimize map[string]any pooling and reuse
- [ ] Implement zero-copy paths where possible
- [ ] Profile type conversion hot paths
- [ ] Optimize batch channel operations

- [ ] Implement parallel resource migration for non-dependent sources
- [ ] Implement connection pooling for destination adapters
- [ ] Implement batch prefetching for source adapters

- [ ] Benchmark all migration paths:
      - [ ] PG to MySQL
      - [ ] PG to PG
      - [ ] MySQL to PG
      - [ ] MySQL to MySQL
      - [ ] SQLite to all destinations
      - [ ] MongoDB to all SQL destinations

- [ ] Memory profiling for 10M row migrations
- [ ] Latency profiling for batch processing

- [ ] Performance tuning guide documentation

**Verification:**
- All migration paths meet 10K rows/sec target
- Memory stable under 500MB for 1M rows
- No performance regression from v1 for PG to MySQL path
- Parallel resource migration provides >50% speedup for independent resources

---

### Phase 27: v2 Documentation & Polish (Days 153-160)

**Objective:** Complete all documentation and prepare for v2 release.

**Deliverables:**

- [ ] Update README.md:
      - New architecture overview
      - All supported migration paths
      - Quick start for each adapter
      - Strategy configuration

- [ ] Update CONFIG.md:
      - v2 schema documentation
      - Strategy options
      - Adapter-specific options
      - Migration from v1 config

- [ ] Create MIGRATING-V1-TO-V2.md:
      - Breaking changes (if any)
      - Configuration migration
      - Behavioral changes

- [ ] Create ARCHITECTURE.md:
      - Hub-and-spoke design
      - Component interactions
      - Extension points

- [ ] Update CHANGELOG.md with v2 features
- [ ] Create per-adapter documentation:
      - PostgreSQL usage guide
      - MySQL usage guide
      - SQLite usage guide
      - MongoDB usage guide

- [ ] API documentation via godoc
- [ ] Example configurations for common scenarios

**Verification:**
- Fresh user can complete migration in <15 min
- All adapters have complete documentation
- Architecture is clearly explained
- v1 users understand migration path

---

### Phase 28: v2 Launch Preparation (Days 161-168)

**Objective:** Final testing, validation, and release preparation.

**Deliverables:**

- [ ] Full regression test suite pass
- [ ] All integration tests pass
- [ ] Performance benchmarks documented
- [ ] Security review completed

- [ ] Binary builds for all platforms:
      - Linux AMD64
      - Linux ARM64
      - macOS AMD64
      - macOS ARM64
      - Windows AMD64

- [ ] Docker image with all adapters
- [ ] Homebrew formula update
- [ ] SHA256 checksums generated

- [ ] Release notes drafted
- [ ] Migration guide finalized
- [ ] Blog post / announcement prepared

- [ ] GitHub Release created (v2.0.0)
- [ ] Documentation site updated

**Verification:**
- All binaries execute on target platforms
- `synq version` shows v2.0.0
- All documented features work as described
- No critical or high severity bugs open

---

## 19. v2 Launch Requirements

### 19.1 Feature Completeness

| Requirement                              | Status Criteria                                    |
|------------------------------------------|----------------------------------------------------|
| Universal GenericRecord/GenericBatch     | All data flows through universal types             |
| SourceAdapter/DestinationAdapter interfaces | All adapters implement segregated interfaces    |
| Pluggable dependency strategies          | 5 strategies implemented and selectable            |
| Adapter registry                         | Dynamic adapter discovery and instantiation        |
| PostgreSQL bidirectional                 | Source and destination functional                  |
| MySQL bidirectional                      | Source and destination functional                  |
| SQLite bidirectional                     | Source and destination functional                  |
| MongoDB bidirectional                    | Source and destination functional                  |
| v1 backwards compatibility               | All v1 tests pass                                  |

### 19.2 Quality Gates

| Gate                | Criteria                                |
|---------------------|-----------------------------------------|
| Regression Tests    | 100% v1 test pass rate                  |
| New Adapter Tests   | >90% coverage for new adapters          |
| Performance         | No regression >10% for v1 paths         |
| Memory              | Stable for 10M row migrations           |
| Documentation       | Complete for all features               |

### 19.3 v2 Launch Checklist

Pre-Launch:
[ ] All v2 phases complete
[ ] Full regression test suite passes
[ ] All four adapters functional bidirectionally
[ ] Performance meets targets
[ ] Documentation complete
[ ] Security review passed
[ ] No open critical bugs

Launch:
[ ] Binaries built for all platforms
[ ] Docker image published
[ ] GitHub Release v2.0.0 created
[ ] Documentation site updated
[ ] Announcement published

Post-Launch:
[ ] Monitor issues for 2 weeks
[ ] Respond to critical issues within 24 hours
[ ] Collect performance feedback
[ ] Plan v2.1 roadmap based on feedback

---

## 20. Future Roadmap (Post-v2)

### v2.1 Planned Adapters

| Adapter        | Priority | Notes                          |
|----------------|----------|--------------------------------|
| CSV/JSON Files | P0       | Common import/export format    |
| Kafka          | P1       | Streaming source/sink          |
| Redis          | P2       | Key-value cache                |
| Elasticsearch  | P2       | Search index population        |
| S3/GCS         | P2       | Cloud object storage           |

### v2.2 Planned Features

| Feature                    | Priority | Notes                              |
|----------------------------|----------|------------------------------------|
| Checkpoint/Resume          | P0       | Critical for large migrations      |
| Parallel Resource Migration| P1       | Performance for independent resources |
| Schema Generation          | P1       | Auto-create destination schema     |
| Real-time CDC Mode         | P2       | Beyond batch migration             |

---

## Appendix D: Interface Definitions Summary

### SourceAdapter

type SourceAdapter interface {
    Connect(ctx context.Context, config AdapterConfig) error
    Close() error
    DiscoverResources(ctx context.Context) ([]Resource, error)
    GetResourceSchema(ctx context.Context, resource string) (*Schema, error)
    GetDependencies(ctx context.Context) ([]Dependency, error)
    StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan GenericBatch, error)
    Capabilities() SourceCapabilities
}

### DestinationAdapter

type DestinationAdapter interface {
    Connect(ctx context.Context, config AdapterConfig) error
    Close() error
    ValidateResource(ctx context.Context, resource string, schema *Schema) error
    PrepareResource(ctx context.Context, resource string, schema *Schema) error
    WriteBatch(ctx context.Context, batch GenericBatch) (*WriteResult, error)
    Commit(ctx context.Context) error
    Capabilities() DestinationCapabilities
}

### DependencyStrategy

type DependencyStrategy interface {
    Name() string
    RequiresMetadata() bool
    Resolve(resources []Resource, deps []Dependency) ([]string, error)
    Validate(resources []Resource, deps []Dependency) error
}

### TypeMappingStrategy

type TypeMappingStrategy interface {
    Name() string
    SupportsMapping(sourceSystem, targetSystem string) bool
    MapType(sourceType string, targetSystem string) (string, error)
    ConvertValue(value any, sourceType, targetType string) (any, error)
}

---

## Appendix E: Migration Path Matrix (v2)

| Source / Dest   | PostgreSQL | MySQL | SQLite | MongoDB |
|-----------------|------------|-------|--------|---------|
| PostgreSQL      | Yes        | Yes   | Yes    | Yes     |
| MySQL           | Yes        | Yes   | Yes    | Yes     |
| SQLite          | Yes        | Yes   | Yes    | Yes     |
| MongoDB         | Yes        | Yes   | Yes    | Yes     |

Total migration paths: 16 (4 x 4)

---

## Appendix F: v2 Directory Structure
```
synq/
|-- cmd/
|   |-- synq/
|       |-- main.go
|-- internal/
|   |-- adapter/
|   |   |-- registry.go              # Adapter registry
|   |   |-- source.go                # SourceAdapter interface
|   |   |-- destination.go           # DestinationAdapter interface
|   |   |-- capabilities.go          # Capability types
|   |   |-- postgres/
|   |   |   |-- source.go
|   |   |   |-- destination.go
|   |   |   |-- types.go
|   |   |-- mysql/
|   |   |   |-- source.go
|   |   |   |-- destination.go
|   |   |   |-- types.go
|   |   |-- sqlite/
|   |   |   |-- source.go
|   |   |   |-- destination.go
|   |   |   |-- types.go
|   |   |-- mongodb/
|   |       |-- source.go
|   |       |-- destination.go
|   |       |-- types.go
|   |-- pipeline/
|   |   |-- orchestrator.go
|   |   |-- streamer.go              # Source streaming
|   |   |-- writer.go                # Destination writing
|   |   |-- transformer.go
|   |   |-- validator.go
|   |-- strategy/
|   |   |-- dependency.go            # DependencyStrategy interface
|   |   |-- topological.go
|   |   |-- alphabetical.go
|   |   |-- explicit.go
|   |   |-- none.go
|   |   |-- parallel.go
|   |-- types/
|   |   |-- record.go                # GenericRecord
|   |   |-- batch.go                 # GenericBatch
|   |   |-- resource.go              # Resource, Schema, Dependency
|   |   |-- pool.go                  # Memory pools
|   |-- convert/
|   |   |-- mapper.go                # TypeMappingStrategy interface
|   |   |-- registry.go              # Type mapping registry
|   |   |-- converters/
|   |       |-- postgres_mysql.go
|   |       |-- mysql_postgres.go
|   |       |-- mongodb_sql.go
|   |       |-- sql_mongodb.go
|   |-- dlq/
|   |   |-- writer.go
|   |-- config/
|       |-- loader.go
|       |-- v1_compat.go             # v1 config compatibility
|-- test/
|   |-- regression/                  # v1 regression tests
|   |-- integration/                 # Cross-adapter tests
|   |-- benchmark/                   # Performance tests
|-- docs/
|   |-- adapter-development.md
|   |-- architecture.md
|   |-- migrating-v1-to-v2.md
|-- go.mod
|-- go.sum
|-- Makefile
|-- README.md
```
