# Synq Performance Benchmarks

> Generated on 2026-08-23 — full-mesh run on Dockerized PostgreSQL 15 / MySQL 8 / MongoDB 6 / SQLite (modernc driver), AMD Ryzen 7 (16 threads), Go 1.2x.
>
> **Suite status:** all 24 benchmarks pass. Dataset ≈ 302K rows per migration (8-table e-commerce schema).

## Test Environment & Verification

| Item | Value |
|---|---|
| Date | 2026-08-23 |
| Containers | `postgres:15-alpine`, `mysql:8.0`, `mongo:6.0`, embedded SQLite |
| Dataset | ~302,000 rows / 8 tables (products w/ BLOBs, customers w/ JSON+TZ, orders, order_items, audit_logs, …) |
| Command | `go test -v -bench=. -benchmem ./tests/benchmark/ -run=^$ -timeout=600s` |
| Result | **24/24 PASS** (189s total) |
| Correctness | Every benchmark validates data integrity after migration (relations preserved / documents preserved) |

## Memory Benchmarks

Performance metrics for a full migration cycle measuring memory allocation and execution time.

| Source | Destination | Time/Op | Memory/Op | Allocations/Op | Notes |
|--------|-------------|---------|-----------|----------------|-------|
| MySQL | Postgres | 0.93s | 167.72 MB | 4,617,533 | 🏆 Fastest |
| MySQL | MongoDB | 0.98s | 428.07 MB | 7,990,504 | NoSQL target |
| Postgres | MongoDB | 1.11s | 489.77 MB | 8,035,410 | NoSQL target |
| MongoDB | Postgres | 2.05s | 319.86 MB | 10,311,800 | High allocations |
| SQLite | MongoDB | 2.35s | 407.08 MB | 7,391,171 | Embedded source |
| SQLite | Postgres | 2.36s | 155.32 MB | 3,548,483 | Lightweight source |
| Postgres | MySQL | 2.21s | 347.78 MB | 3,490,951 | Balanced |
| MongoDB | MySQL | 2.67s | 436.56 MB | 9,205,060 | Memory intensive |
| SQLite | MySQL | 4.51s | 225.35 MB | 2,355,316 | Embedded source |
| MySQL | SQLite | 5.13s | 168.05 MB | 2,971,217 | SQLite bottleneck |
| Postgres | SQLite | 5.16s | 157.35 MB | 3,073,939 | SQLite bottleneck |
| MongoDB | SQLite | 5.59s | 340.79 MB | 9,178,063 | SQLite bottleneck |

## Throughput Benchmarks

Processing speed measured in rows per second.

| Source | Destination | Time/Op | Throughput | Memory/Op | Allocations/Op |
|--------|-------------|---------|------------|-----------|----------------|
| MySQL | MongoDB | 0.90s | **336,179 rows/sec** ⚡ | 480.78 MB | 8,053,815 |
| MySQL | Postgres | 0.90s | **333,633 rows/sec** ⚡ | 145.63 MB | 4,582,792 |
| Postgres | MongoDB | 0.95s | 318,792 rows/sec | 452.93 MB | 7,960,978 |
| Postgres | MySQL | 1.56s | 192,867 rows/sec | 347.60 MB | 3,478,558 |
| MongoDB | Postgres | 1.94s | 155,478 rows/sec | 317.31 MB | 10,308,906 |
| SQLite | Postgres | 2.21s | 136,740 rows/sec | 155.32 MB | 3,548,085 |
| MongoDB | MySQL | 2.26s | 133,505 rows/sec | 455.47 MB | 9,224,344 |
| SQLite | MongoDB | 2.34s | 128,911 rows/sec | 404.53 MB | 7,390,205 |
| SQLite | MySQL | 4.29s | 70,319 rows/sec | 225.20 MB | 2,355,161 |
| MySQL | SQLite | 4.82s | 62,530 rows/sec | 168.42 MB | 2,971,037 |
| Postgres | SQLite | 4.95s | 60,894 rows/sec | 156.26 MB | 3,073,554 |
| MongoDB | SQLite | 5.39s | 55,988 rows/sec | 339.94 MB | 9,177,822 |

## Throughput Matrix (Rows/Sec)

| Destination ⬇️ / Source ➡️ | **PostgreSQL** | **MySQL** | **SQLite** | **MongoDB** |
| :--- | :--- | :--- | :--- | :--- |
| **PostgreSQL** | *N/A* | **333,633** 👑 | **136,740** 🚀 | **155,478** 🚀 |
| **MongoDB** | **318,792** 🚀 | **336,179** 👑 | **128,911** 🚀 | *N/A* |
| **MySQL** | **192,867** ⚡ | *N/A* | **70,319** ⚡ | **133,505** ⚡ |
| **SQLite** | **60,894** 🟢 | **62,530** 🟢 | *N/A* | **55,988** 🟢 |

## Key Insights

1. **PostgreSQL destination (COPY protocol):** Writing to Postgres uses the binary `COPY` protocol — consistently >130K rows/sec even from a file-based source.
2. **MySQL → Mongo/Postgres are the peak lanes (~335K rows/sec):** batched BSON inserts and COPY saturate localhost links with sub-second full migrations.
3. **SQLite destinations trade throughput for safety:** as of this run every pooled connection gets `busy_timeout(5000)` + WAL via DSN params and the pool is capped at 4 writers (`SetMaxOpenConns(4)`). This costs ~20% vs earlier runs (~76K → ~61K rows/sec) but eliminates spurious `SQLITE_BUSY` failures during concurrent fallback writes and makes stop/resume idempotent. The trade is deliberate: correctness over raw speed on a single-writer engine.
4. **SQL ↔ NoSQL overhead:** Mongo paths allocate ~2-3x more memory than SQL→Postgres lanes due to BSON serialization and dynamic document maps.

## Reproduce

```bash
# 1. Clean environment for fair numbers
docker compose down -v && make up

# 2. Full suite (Throughput + Memory), ~3 minutes
go test -v -bench=. -benchmem ./tests/benchmark/ -run=^$ -timeout=600s | tee benchmark_results.log

# Single lane example
go test -bench='BenchmarkFullMeshThroughput/postgres_to_sqlite' -benchmem -run=^$ ./tests/benchmark
```
