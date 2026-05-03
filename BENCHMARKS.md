# Synq Performance Benchmarks

> Generated on May 3, 2026 (Post V2 Optimizations)

## Memory Benchmarks

Performance metrics for a full migration cycle measuring memory allocation and execution time.

| Source | Destination | Time/Op | Memory/Op | Allocations/Op | Notes |
|--------|-------------|---------|-----------|----------------|-------|
| MySQL | Postgres | 0.96s | 172.66 MB | 4,909,223 | 🏆 Most optimized |
| MySQL | MongoDB | 1.15s | 535.55 MB | 8,435,819 | Balanced throughput |
| Postgres | MongoDB | 1.31s | 507.43 MB | 8,345,407 | Optimized BSON |
| MongoDB | Postgres | 1.62s | 358.33 MB | 10,211,432 | High allocations |
| SQLite | Postgres | 2.11s | 135.12 MB | 4,112,031 | Keyset pagination |
| MongoDB | MySQL | 2.60s | 502.68 MB | 10,708,783 | NoSQL to SQL |
| MySQL | SQLite | 4.14s | 163.53 MB | 3,810,447 | SQLite write speed |
| Postgres | SQLite | 4.22s | 152.63 MB | 3,922,879 | SQLite write speed |
| MongoDB | SQLite | 4.84s | 341.11 MB | 10,028,072 | Complex conversion |

## Throughput Benchmarks

Processing speed measured in rows per second.

| Source | Destination | Throughput | Baseline (v0.5) | Improvement |
|--------|-------------|------------|-----------------|-------------|
| **MySQL** | **Postgres** | **311,234 rows/sec** ⚡ | 192,493 | **+61%** |
| **MySQL** | **MongoDB** | **260,376 rows/sec** | 146,227 | **+78%** |
| **Postgres** | **MongoDB** | **229,786 rows/sec** | 171,640 | **+34%** |
| **Postgres** | **MySQL** | **139,608 rows/sec** | 106,959 | **+30%** |
| **MongoDB** | **Postgres** | **131,881 rows/sec** | 135,226 | - |
| **MongoDB** | **MySQL** | **115,715 rows/sec** | 82,015 | **+41%** |
| **MySQL** | **SQLite** | **72,834 rows/sec** | 49,736 | **+46%** |
| **Postgres** | **SQLite** | **71,414 rows/sec** | 50,472 | **+41%** |
| **MongoDB** | **SQLite** | **62,246 rows/sec** | 47,602 | **+30%** |
