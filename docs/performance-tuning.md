# Performance Tuning Guide

Synq v2 is designed for high-throughput database migrations. This guide explains how to tune configuration parameters (`batch_size`, `workers`, memory settings) to optimize performance for your specific environment.

## Key Configuration Parameters

### 1. Batch Size (`--batch-size`)
* **Default:** 5000
* **Impact:** Controls memory usage and transaction overhead.
* **Tuning:**
    * **Increase (10k-50k):** If rows are small (e.g., simple ID/Name tables) and network latency is high.
    * **Decrease (500-2000):** If rows contain large text/BLOB data or if you encounter memory pressure/OOM errors.

### 2. Worker Count (`--workers`)
* **Default:** 4
* **Impact:** Controls parallelism and database connection usage.
* **Tuning:**
    * **CPU Bound:** Set to `NumCPU()`.
    * **IO Bound (Network/Disk):** Set to `NumCPU() * 2` or `NumCPU() * 4`.
    * **Limitations:** For SQLite destinations, `workers: 1` is still recommended. Synq now auto-configures every pooled SQLite connection with WAL, `synchronous=NORMAL` and a 5s `busy_timeout` via DSN pragmas, and caps the writer pool at 4 — so concurrent fallback writers can no longer trigger instant `SQLITE_BUSY` errors.

### 3. Connection Pooling
Synq maintains connection pools for destination databases to support concurrent workers.
* **MySQL:** Set via `adapter_options` -> `max_conns`. Defaults to 25.
* **PostgreSQL:** Uses `pgxpool`. Size scales automatically but can be constrained via connection string parameters (e.g., `?pool_max_conns=20`).
* **SQLite:** Writer pool capped at 4 (`SetMaxOpenConns(4)`); per-connection pragmas applied automatically via DSN (`_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)`).

## Optimization Scenarios

### Low Memory Environment (<512MB RAM)
If running on a small container or shared instance:
```yaml
settings:
  batch_size: 1000
  workers: 2
```

-   **Environment Variable:** `GOGC=50` (Forces more frequent garbage collection).

### High Throughput / Large Dataset (>100M rows)

If network bandwidth and DB IOPS are ample:

YAML

```
settings:
  batch_size: 10000
  workers: 16

```

-   **Note:** Ensure your database `max_connections` setting can handle `workers + overhead`.

### Handling Large Objects (BLOBs/JSON)

If migrating tables with `longtext` or `bytea` columns >1MB:

YAML

```
settings:
  batch_size: 100  # drastically reduce batch size
  workers: 4

```

Troubleshooting Performance
---------------------------

1.  **"database is locked" (SQLite):** Should no longer occur — Synq applies WAL + 5s `busy_timeout` on every connection automatically. If you still see it, set `workers: 1`.

2.  **High Memory / OOM:** Reduce `batch_size`.

3.  **Slow Throughput:** Check network latency. Increase `batch_size` to amortize round-trip time.

4.  **Connection Errors:** Check database `max_connections` vs Synq `workers`.

Reference Throughput (2026-08-23 full-mesh run, ~302K rows)
-----------------------------------------------------------

| Destination | Typical range | Best lane |
|---|---|---|
| PostgreSQL | 136K – 334K rows/sec | mysql → postgres (333K) |
| MongoDB | 128K – 336K rows/sec | mysql → mongodb (336K) |
| MySQL | 70K – 193K rows/sec | postgres → mysql (193K) |
| SQLite | 56K – 70K rows/sec | sqlite → mysql (70K) |

Full data: [BENCHMARKS.md](../BENCHMARKS.md).