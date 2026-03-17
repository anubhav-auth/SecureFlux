# Synq Performance Benchmarks

> Generated on 2025-12-19

## Memory Benchmarks

Performance metrics for a full migration cycle measuring memory allocation and execution time.

| Source | Destination | Time/Op | Memory/Op | Allocations/Op | Notes |
|--------|-------------|---------|-----------|----------------|-------|
| MySQL | Postgres | 0.69s | 161.09 MB | 3,868,727 | 🏆 Fastest |
| Postgres | MongoDB | 0.92s | 330.27 MB | 5,859,638 | NoSQL target |
| MySQL | MongoDB | 1.03s | 333.32 MB | 5,716,823 | NoSQL target |
| MongoDB | Postgres | 1.29s | 242.96 MB | 7,950,448 | High allocations |
| SQLite | Postgres | 1.51s | 120.13 MB | 2,970,838 | Lightweight source |
| SQLite | MongoDB | 1.74s | 297.71 MB | 5,305,332 | Embedded source |
| Postgres | MySQL | 2.01s | 207.07 MB | 3,840,064 | Balanced |
| MongoDB | MySQL | 2.10s | 333.71 MB | 7,902,814 | High allocations |
| MongoDB | SQLite | 3.40s | 254.46 MB | 7,369,130 | SQLite bottleneck |
| MySQL | SQLite | 3.52s | 135.15 MB | 2,751,086 | SQLite bottleneck |
| Postgres | SQLite | 3.59s | 131.15 MB | 3,063,389 | SQLite bottleneck |
| SQLite | MySQL | 4.52s | 187.36 MB | 2,866,142 | Embedded source |

## Throughput Benchmarks

Processing speed measured in rows per second.

| Source | Destination | Time/Op | Throughput | Memory/Op | Allocations/Op |
|--------|-------------|---------|------------|-----------|----------------|
| MySQL | Postgres | 0.51s | 588,646 rows/sec ⚡ | 150.47 MB | 3,855,663 |
| MySQL | MongoDB | 0.89s | 337,880 rows/sec | 320.29 MB | 5,699,902 |
| Postgres | MongoDB | 0.94s | 322,518 rows/sec | 320.25 MB | 5,846,229 |
| MongoDB | Postgres | 1.30s | 232,233 rows/sec | 257.32 MB | 7,972,908 |
| MongoDB | MySQL | 1.53s | 197,216 rows/sec | 383.48 MB | 7,953,775 |
| Postgres | MySQL | 1.55s | 194,954 rows/sec | 243.04 MB | 3,873,332 |
| SQLite | Postgres | 1.57s | 192,211 rows/sec | 120.25 MB | 2,970,923 |
| SQLite | MongoDB | 2.01s | 149,787 rows/sec | 295.81 MB | 5,305,264 |
| MongoDB | SQLite | 2.63s | 114,624 rows/sec | 255.86 MB | 7,369,167 |
| Postgres | SQLite | 3.65s | 82,592 rows/sec | 130.04 MB | 3,063,160 |
| MySQL | SQLite | 3.73s | 80,951 rows/sec | 135.70 MB | 2,751,089 |
| SQLite | MySQL | 4.50s | 67,014 rows/sec | 186.90 MB | 2,866,151 |