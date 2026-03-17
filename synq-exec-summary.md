# Synq — Executive Product & Strategy Summary

## What We Are

**Synq** is a high-performance, single-binary database migration and replication CLI tool written in Go.

**Core Value Proposition:** 
The tool you reach for when Airbyte is too heavy and AWS DMS is too locked-in.
- Zero infrastructure required (no Kafka, Docker Compose, or cloud account)
- 588,000 rows/sec throughput (same-VPC: 150k-300k rows/sec)
- Single binary, fully self-contained, works on any machine
- Pluggable adapter architecture (extensible)

---

## What We Have NOW

### Current Adapters (4 Total)
| Database | Source | Dest | Tech |
|----------|--------|------|------|
| PostgreSQL | ✅ | ✅ | pgxpool, binary COPY, server-side cursors |
| MySQL | ✅ | ✅ | connection pooling, chunked bulk INSERT |
| SQLite | ✅ | ✅ | WAL mode, forced single-worker (file-level locks) |
| MongoDB | ✅ | ✅ | async BSON batching, unordered BulkWrite |

### Core Features Shipped
- **Pipeline:** Fetcher → Transformer → Loader with backpressure
- **Strategies:** 6 dependency resolution modes (topological, alphabetical, parallel, explicit, none, dependency)
- **Type Mapping:** Full cross-DB type conversion matrix + 3 strategies (auto, strict, permissive)
- **Data Control:** Table filters (glob patterns), column transformations (drop, mask, lowercase, uppercase, default, truncate)
- **Reliability:** Dead Letter Queue (DLQ), error threshold, graceful shutdown, SIGTERM handling
- **Security:** PII audit scanner (emails, SSNs, credit cards via Luhn, US phone numbers)
- **CLI Commands:** `synq migrate`, `synq validate`, `synq audit`, `synq adapters`
- **Testing:** Full mesh benchmarks (16 permutations), compliance suite, resiliency tests, e2e integration

---

## Honest Strengths vs Gaps

### ✅ Genuine Strengths
- Exceptional engineering quality — top 1% of CS student projects
- Single-binary advantage is real and defensible vs all competitors
- **Subsetting + export use case is novel** (no major competitor owns this)
- Adapter plugin architecture allows community extension without core changes
- Real performance numbers with transparent methodology

### ❌ Real Gaps (Pre-Production)
1. **4 adapters is proof-of-concept, not product** — need CSV + SQL Server + Redis minimum
2. **No migration locking** — two simultaneous runs silently double-write (CORRECTNESS BUG)
3. **No startup connection retry** — fails immediately if DB not ready (common in k8s)
4. **TLS off by default** — should be required; `--allow-insecure` must be explicit
5. **No schema drift detection** — undefined behavior if schema changes mid-migration
6. **`dry-run` is fake** — just an alias for `validate`
7. **No duplicate run detection** — rerunning without `--resume` duplicates all data
8. **SQLite destination is misleading** — document as source-only
9. **No real checkpoint/resume** — large migrations (>1B rows) restart from row 0 on failure

---

## What We Need to Build (Phase Priority)

### Phase 1 — Robustness (Required for "production-safe")
- [ ] Auto schema creation (PrepareResource DDL generation)
- [ ] Circular FK dependency detection + `--break-cycles` flag
- [ ] **Checkpoint & Resume** — resume from last checkpoint, not row 0
- [ ] `--continue-on-error` flag — skip failed tables
- [ ] Loader retry with exponential backoff (3 attempts before DLQ)
- [ ] **CSV / flat file adapter** (universal bridge — highest priority)

**Impact:** Makes Synq viable for any single-run migration

### Phase 2 — Visibility (Make it observable)
- [ ] Live TUI progress (`--watch` flag) — bubbletea + bubbles
- [ ] Prometheus metrics (`--metrics-port`)
- [ ] OpenTelemetry tracing (OTEL)
- [ ] Webhook notifications (Slack, PagerDuty, Teams)
- [ ] **SQL Server adapter** (30% developer usage, biggest enterprise source)
- [ ] **Redis adapter** (28% developer usage, cache-to-DB pattern)

**Impact:** Teams monitor migrations without SSH access

### Phase 3 — Data Control (Marketplace use case)
- [ ] Column projection — `SELECT col1, col2` instead of `SELECT *`
- [ ] Row filtering + limiting — `WHERE` predicates pushed to source
- [ ] New transformer actions: `rename`, `hash`, `cast`, `regex_replace`
- [ ] **`synq export` command** — shaped data slices (UX, not YAML config)
- [ ] **`synq recommend` command** — batch-size, workers, system spec, ETA
- [ ] **MariaDB, CockroachDB, ClickHouse, DuckDB adapters**

**Impact:** Enterprise teams subset data safely; engineers get data-driven recommendations

### Phase 4 — UX Polish
- [ ] `synq plan` TUI — ASCII DAG with FK edges, layers, row counts, ETA
- [ ] `synq report` TUI — color-coded results (✅/⚠️/❌), scrollable DLQ
- [ ] Real `synq dry-run` — `COUNT(*)` + duration + schema check (zero writes)
- [ ] **Snowflake, BigQuery, Elasticsearch adapters**

**Impact:** Developers understand exactly what will happen before running

### Phase 5 — Scale (Remove single-binary ceiling)
- [ ] Parallel table partitioning — split large tables into PK ranges
- [ ] Binary COPY for all SQL→Postgres paths
- [ ] Parallel `COUNT(*)` pre-flight
- [ ] Connection pool pre-warming
- [ ] Double-buffer async writes
- [ ] Auto batch size tuning

**Scales single-binary ceiling from ~5B to ~50-500B rows without new infrastructure**

### Phase 6 — CDC / Real-Time Replication (Biggest lift)
- [ ] `Operation` field on `GenericRecord` (insert/update/delete)
- [ ] **MongoDB Change Streams CDC** (ship first — cleanest API, lowest risk)
- [ ] **PostgreSQL WAL logical replication CDC** (highest user demand)
- [ ] **MySQL binlog CDC**
- [ ] `synq watch` command — long-running, at-least-once delivery

**Impact:** Synq becomes a continuous replication tool (completely different product category)

---

## Database Support Roadmap

### 🔴 Must-Have (Before claiming production-ready)
| DB | Why | Phase |
|---|---|---|
| **CSV / S3 / Flat File** | Universal bridge — any tool can export CSV. Doubles compatibility. | Phase 1 |
| **SQL Server** | 30.1% developer usage. Largest enterprise migration source. | Phase 2 |
| **Redis** | 28% developer usage. Cache-as-primary-DB → mature databases. | Phase 2 |

### 🟡 Good to Have
| DB | Why | Phase |
|---|---|---|
| **MariaDB** | 80% code reuse from MySQL. Massive legacy hosting footprint. | Phase 3 |
| **CockroachDB** | Postgres wire-compatible. Distributed SQL migration use case. | Phase 3 |
| **ClickHouse** | Fastest-growing OLAP DB. SQL → ClickHouse is common migration pattern. | Phase 3 |
| **DuckDB** | Growing locally-hosted analytics. Pairs naturally with CSV adapter. | Phase 3 |

### 🟢 Nice to Have (High value, high complexity — later)
| DB | Why | Phase |
|---|---|---|
| **Snowflake** | Enterprise analytics. Requires COPY INTO staging + IAM auth. | Phase 4+ |
| **BigQuery** | Same architecture as Snowflake. Streaming vs batch adds complexity. | Phase 4+ |
| **Elasticsearch** | Document migration (MongoDB → ES). GenericRecord maps to JSON docs. | Phase 4+ |

### ❌ Skip for Now
- **Oracle / DB2** — Go driver painful; no community demand yet
- **Cassandra** — Wide-column semantics don't map to batch pipeline
- **Kafka** — Message bus, not database
- **DynamoDB** — AWS-specific; limited migration demand

---

## Performance Benchmarks

### Real Throughput (rows/sec on localhost Docker)
| Source → Dest | Throughput | Memory | Notes |
|---|---|---|---|
| MySQL → Postgres | **588,646** 🏆 | 150 MB | Binary COPY, fastest overall |
| MySQL → MongoDB | 337,880 | 320 MB | Async BSON batching |
| Postgres → MongoDB | 322,518 | 320 MB | |
| MongoDB → Postgres | 232,233 | 257 MB | |
| Postgres → MySQL | 194,954 | 243 MB | INSERT overhead |
| SQLite → Postgres | 192,211 | 120 MB | Most memory efficient |

### Real-World Duration Estimates (Same-VPC, 290k rows/sec)
| Dataset Size | Duration | Feasibility |
|---|---|---|
| 10 million rows | ~35 seconds | ✅ Easy |
| 1 billion rows | ~57 minutes | ✅ Fine |
| 10 billion rows | ~9.5 hours | ✅ Acceptable with checkpoint/resume |
| 100 billion rows | ~4 days | ⚠️ Requires Phase 5 partitioning |
| 1 trillion rows | ~40 days | ❌ Requires distributed workers |

### Why 4.6x Improvement Over Previous Benchmarks
- Global `sync.Pool` shared between source & loader (not per-resource)
- Pre-allocated scan slices reused per batch (not allocated per-row)
- Binary COPY tuning on Postgres destination

---

## Competitive Positioning

### Market Gap Synq Owns
**Lightweight, self-hosted, zero-infrastructure, developer-first data movement with built-in subsetting and PII masking.**

### vs Competitors
| Tool | Strength | Weakness | Synq Advantage |
|---|---|---|---|
| **Airbyte** | 400+ connectors, large community | Requires Docker, JVM, overkill | 10× simpler, faster throughput |
| **AWS DMS** | Reliable, fully managed | Expensive, locked-in, ~30 endpoints | Self-hosted, free, cloud-agnostic |
| **Debezium** | Best CDC correctness | Requires Kafka, complex ops | Zero infrastructure |
| **pgloader** | Fast, battle-tested | Postgres-only, no CDC, unmaintained | Multi-DB, CDC coming, active |
| **Fivetran** | Enterprise polish, SLA | Very expensive, SaaS-only | Free, self-hosted, open-source |

---

## Target Users

### Primary (Most Reachable)
1. **Startup Backend Engineers (Series A–C)** — Moving MySQL → Postgres as they scale. One-time job, no data team.
2. **Platform / DevOps Engineers** — Building internal tooling. Need binary for Kubernetes. Want metrics & exit codes, no SaaS.
3. **Data Engineers at Mid-Size Companies** — Multi-table migrations. "Get this data into X by Friday?"
4. **Developer Experience / Internal Platform Teams** — Seeding staging, anonymizing prod data, sharing slices with customers.

### Secondary (Higher LTV, Longer Sales Cycle)
- Agencies & consultants (reuse across 10–20 projects/year)
- Enterprise data teams (Phase 4+ timeline) — SOC2, HIPAA, GDPR compliance

---

## Monetization Strategy

### Tier 1 — Free Forever (Open Source, MIT License)
All current features + Phase 1–2 features.
**Why:** Build GitHub stars, community, word-of-mouth. Engineers using free version become champions for paid version inside companies.

### Tier 2 — Synq Pro (~$49–99/month per org)
- `synq watch` (CDC) — real-time replication
- `synq export` with saved presets
- Checkpoint/resume for large migrations
- Webhook notifications + OpenTelemetry tracing
- Priority email support

**Why:** Teams relying on CDC will pay for reliability. Consultants using weekly will expense easily.

### Tier 3 — Synq Enterprise (Custom, ~$500–2,000/month)
- SSO / SAML
- Role-based access control
- Immutable migration audit log (SOC2/HIPAA/GDPR)
- PII policy enforcement (org-level column blocking)
- SLA + dedicated support
- Air-gapped offline install

**Why:** Every enterprise IT policy requires SSO. Compliance teams need audit trails.

### Tier 4 — Synq Cloud (Usage-based, later)
Hosted version: users connect databases, Synq runs on managed infrastructure.
Priced per GB migrated or per million rows.

### Monetization Timeline
| Stage | Action | Target |
|---|---|---|
| Now | Open source. Get GitHub stars. No monetization. | 500 stars |
| Phase 1–2 | Launch publicly (ProductHunt, HN, Reddit). Email waitlist. | 50+ active users |
| Phase 3 | Launch Pro tier. 50–100 orgs @ $49/month. | $2,500–5,000 MRR |
| Phase 4 | Direct outreach. Enterprise tier. 3–5 @ $500–1k/month. | +$2,000–5,000 MRR |
| Phase 6 | CDC proven. Grow Pro aggressively. Evaluate Cloud. | $10,000+ MRR |

---

## Positioning & Messaging

### Core Identity
> Synq is the tool you reach for when Airbyte is too heavy and AWS DMS is too locked-in.
> 
> A single binary. No Kafka. No Docker Compose. No cloud account.
> Move data between your databases — or share a shaped, masked, row-limited slice of one — in a single command.

### By Context
| Audience | Line |
|---|---|
| **GitHub README** | "The fastest way to move data between databases. Single binary, no infrastructure, 588k rows/sec." |
| **Hacker News** | "We built a database migration tool that fits in a scratch container, hits 588k rows/sec, and needs zero infrastructure" |
| **Tech interview** | "Go-based ETL engine with pluggable adapters, topological dependency resolution, CDC replication, and a streaming pipeline achieving 588k rows/sec" |
| **Enterprise buyer** | "Self-hosted alternative to Fivetran with zero vendor lock-in, built-in PII audit, column masking, and data subsetting" |

### What NOT to Claim
- Don't position on connector count vs Airbyte (4 vs 400 — you lose)
- Don't claim production-ready CDC until MongoDB + Postgres WAL validated in production
- **Always caveat 588k rows/sec:** "measured on localhost Docker containers — same-VPC migrations typically achieve 150k–300k rows/sec"

---

## Optimization Priorities

### What Drives Performance
- **Postgres destination:** Binary COPY protocol bypasses SQL parser
- **MongoDB destination:** Async BSON batching + unordered BulkWrite
- **SQLite destination:** Forced single-worker (file-level locks)
- **MySQL destination:** Pre-sorted column batches maximize server-side statement caching
- **All paths:** Global `sync.Pool` eliminates per-row heap allocation

### Architecture Principles
- Kahn's algorithm for topological sort (detects cycles naturally)
- Adapter registry pattern (plugins without core changes)
- Streaming pipeline with buffered Go channels (backpressure)
- Zero-allocation hot path (pre-allocated scan slices, pool reuse)
- Server-side cursors on Postgres (avoid client OOM on 50B row tables)

---

## What Could Go Wrong (Honest Assessment)

### Existential Risks
1. **Monetization fails** — nobody pays for CDC, Pro tier gets zero uptake, ends up as free hobby project
2. **CDC bugs are subtle** — real-time replication at scale has correctness edge cases; bugs destroy credibility
3. **Competitor adds single-binary option** — Airbyte ships "lite", AWS DMS gets cheaper; market window closes
4. **Adapter maintenance becomes burden** — community contributions half-tested; 20 adapters with 30 bugs makes product worse

### Mitigations
- **Monetization:** Ship Pro early with real paying customers before Phase 6. Validate $500/month first.
- **CDC:** Ship MongoDB first (cleanest API). Run against real workloads for 6 months before claiming stability.
- **Competition:** You're 3–6 months ahead now. Use that time to establish brand and community.
- **Adapters:** Gate new adapters on passing full compliance suite. 4 great adapters > 20 broken adapters.

---

## Key Insight: What You Actually Own

**Data subsetting with single-binary deployment.**

Nobody in the market owns this combination:
- Airbyte has subsetting but requires Compose
- AWS DMS has deployment but not subsetting
- Fivetran has both but is SaaS-only
- pgloader has single-binary but not subsetting

This is your defensible moat. Every other feature (CDC, adapters, performance) can be copied. **Subsetting + single binary is the product.**

---

## Next Steps (Recommended)

**Before any open-source launch, fix Phase 1 bugs:**
1. Migration locking (advisory lock on destination)
2. Startup connection retry (10 attempts, 500ms backoff)
3. Circular dependency detection (actionable error)
4. Auto schema creation (PrepareResource DDL)
5. **Real checkpoint/resume** (mandatory for >1B row datasets)
6. CSV adapter (universal bridge)

These 6 fixes + 4 existing adapters = **actually credible as a tool, not a prototype.**

Then: ProductHunt launch → GitHub stars → paying customers → Phase 2 → proper business.