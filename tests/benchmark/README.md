# 🚀 Synq Performance Benchmarks

This directory contains the comprehensive stress testing and performance benchmarking suite for **Synq**.

These benchmarks validate the core data movement engine against **12 different database permutations** (Full Mesh), measuring throughput, memory efficiency, and data integrity under high concurrency.

## 🏆 Performance Highlights

Synq is optimized for **massive throughput** and **low resource footprint**. Latest full run: **2026-08-23**, 24/24 benchmarks passing.

| Metric | Result |
| :--- | :--- |
| **Peak Throughput** | **~336,000 rows/sec** (MySQL → MongoDB / MySQL → PostgreSQL) |
| **Fastest Full Migration** | **< 1 second** for ~302K rows (SQL → Postgres/Mongo lanes) |
| **Average Throughput** | **~167,000 rows/sec** across all 12 paths |
| **Total Volume** | **~3.6 Million Rows** migrated across the suite in ~3 minutes |
| **Stability** | **100% Success Rate** (24/24 Scenarios Passed, integrity validated per run) |
| **Memory Efficiency** | **~0.5–1.5 KB** allocated per row migrated |

---

## 📊 Throughput Matrix (Rows/Sec)

Latest measured write speed (rows per second) for each Source $\to$ Destination path.

| Destination ⬇️ / Source ➡️ | **PostgreSQL** | **MySQL** | **SQLite** | **MongoDB** |
| :--- | :--- | :--- | :--- | :--- |
| **PostgreSQL** | *N/A* | **333,633** 👑 | **136,740** 🚀 | **155,478** 🚀 |
| **MongoDB** | **318,792** 🚀 | **336,179** 👑 | **128,911** 🚀 | *N/A* |
| **MySQL** | **192,867** ⚡ | *N/A* | **70,319** ⚡ | **133,505** ⚡ |
| **SQLite** | **60,894** 🟢 | **62,530** 🟢 | *N/A* | **55,988** 🟢 |

### 💡 Key Technical Insights

1.  **Postgres Optimization (CopyFrom):** Writing to PostgreSQL uses the binary `COPY` protocol instead of standard `INSERT` statements — consistently >130K rows/sec even from file-based sources.
2.  **Peak lanes (~335K rows/sec):** MySQL → MongoDB and MySQL → PostgreSQL complete a full ~302K-row migration in under a second on localhost.
3.  **SQLite destination safety settings:** Every pooled SQLite connection now receives `journal_mode=WAL`, `synchronous=NORMAL` and `busy_timeout=5000` via DSN pragmas, with the writer pool capped at 4. This costs ~20% throughput vs earlier runs but guarantees zero `SQLITE_BUSY` failures under concurrent fallback writes and makes stop/resume migrations idempotent.
4.  **MySQL Deterministic SQL:** MySQL as a destination delivers 70K–193K rows/sec depending on source, using optimized transaction batches with pre-sorted columns to maximize server-side statement caching.

---

## 📉 Resource Efficiency (Detailed)

The table below details memory pressure and CPU work (allocations) for **migrating a standardized dataset of ~302,000 rows** (latest run, 2026-08-23).

| Source | Destination | Time/Op | Memory Usage (Total)* | Allocations (Ops) | Efficiency Tier |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **SQLite** | **Postgres** | 2.21s | **155 MB** | **3.5 M** | 💎 **Ultra-Efficient** |
| **Postgres** | **SQLite** | 4.95s | **156 MB** | **3.1 M** | 💎 **Ultra-Efficient** |
| **MySQL** | **Postgres** | 0.90s | **146 MB** | **4.6 M** | 💎 **Ultra-Efficient** |
| **MySQL** | **SQLite** | 4.82s | **168 MB** | **3.0 M** | 💎 **Ultra-Efficient** |
| **SQLite** | **MySQL** | 4.29s | **225 MB** | **2.4 M** | 🟢 **Very High** |
| **MongoDB** | **Postgres** | 1.94s | **317 MB** | **10.3 M** | 🟡 **Moderate** |
| **MongoDB** | **SQLite** | 5.39s | **340 MB** | **9.2 M** | 🟡 **Moderate** |
| **Postgres** | **MySQL** | 1.56s | **348 MB** | **3.5 M** | 🟢 **Very High** |
| **SQLite** | **MongoDB** | 2.34s | **405 MB** | **7.4 M** | 🟠 **Intensive** |
| **MySQL** | **MongoDB** | 0.90s | **481 MB** | **8.1 M** | 🟠 **Intensive** |
| **MongoDB** | **MySQL** | 2.26s | **455 MB** | **9.2 M** | 🟡 **Moderate** |
| **Postgres** | **MongoDB** | 0.95s | **453 MB** | **8.0 M** | 🟠 **Intensive** |

*\* **Memory Usage (Total):** Represents the cumulative bytes allocated during the process (Garbage Collection churn). It does not represent the peak RAM usage, which stays significantly lower (typically < 100MB).*

### Analysis
* **SQL $\to$ SQL:** Extremely lean. Strongly typed structs allow zero-allocation hot paths.
* **SQL $\leftrightarrow$ NoSQL:** Higher overhead (approx. 50-70% more memory) due to `BSON` serialization and dynamic map parsing required for MongoDB.

---

## 🏃 Run it Yourself

You can reproduce these results on your local machine.

### Prerequisites
Ensure your Docker environment is clean and running:
```bash
# 1. Clean up old volumes to ensure fair testing
docker compose down -v

# 2. Start fresh containers
make up
```
### Running the Suite

Run the full benchmark suite (Throughput + Memory profiling):



```
go test -v -bench=. -benchmem ./tests/benchmark/ -run=^$ -timeout=600s | tee benchmark_results.log

```

-   `-bench=.`: Run all benchmarks.

-   `-benchmem`: Capture memory allocation statistics.

-   `-timeout=600s`: The full suite takes ~3 minutes; explicit timeout avoids truncation on slower machines.

-   `-run=^$`: Skip standard unit tests (focus only on benchmarks).

## 🔬 Detailed Methodology

To ensure the benchmark results represent real-world enterprise scenarios, we moved beyond simple "row counting" and implemented a rigorous stress test suite.

### 1. The "Full Mesh" Strategy
Most tools only test Happy Paths (e.g., MySQL → Postgres). We tested the **entire matrix** of 16 permutations ($4 \text{ Sources} \times 4 \text{ Destinations}$) to expose edge cases in driver implementations:
* **SQL ↔ SQL:** Validates strict type mapping and transaction boundaries.
* **SQL ↔ NoSQL:** Validates denormalization (BSON handling) and dynamic schema adaptation.
* **File ↔ Server:** Validates lock handling (SQLite) vs. network latency (Postgres/Mongo).

### 2. Concurrency & Locking Profile
We tuned the concurrency model to match the architecture of the destination database:
* **Server Databases (Postgres, MySQL, Mongo):** Ran with **8 Parallel Workers**. This saturates the network link and CPU, proving the orchestrator's ability to manage high-concurrency pipelines without race conditions.
* **File Databases (SQLite):** Ran with **1 Serialized Worker**. Since SQLite is a single-writer system, this proves Synq's adaptability—automatically handling backpressure and avoiding "Database Locked" errors without crashing.

### 3. The "Stress" Dataset
We did not use random strings. The test data was cryptographically generated to mimic a complex E-Commerce schema with **High-Fidelity Data Types**:

| Table | Vol (Rows) | Complexity Factor | What it Tests |
| :--- | :--- | :--- | :--- |
| **Products** | 500 | **BLOB / Binary** | Includes 128-byte raw binary image data to test null-byte safety and allocation overhead. |
| **Customers** | 10,000 | **JSON & Time** | Includes nested JSON `preferences` and `TIMESTAMPTZ` to verify timezone consistency across engines. |
| **Orders** | 40,000 | **Foreign Keys** | Heavily interlinked with Customers/Providers to test Topological Sort dependency resolution. |
| **Order Items** | 100,000 | **High Volume** | The primary throughput stressor. Tests batching efficiency and transaction commit speeds. |
| **Audit Logs** | 100,000 | **Text / Logs** | Unstructured text data to test string escaping and encoding (UTF-8) reliability. |

**Total Volume:** ~300,000 rows migrated per test run.
**Total Throughput:** ~6.4 Million rows moved across the full suite.

### 4. Hardware Constraints
The tests were run in a **Dockerized Environment** on consumer hardware (AMD Ryzen 7), simulating a constrained generic cloud instance (e.g., AWS t3.large or k8s pod). This demonstrates that Synq is highly efficient and does not require massive dedicated servers to achieve 100k+ rows/sec.