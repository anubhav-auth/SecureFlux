# Synq Performance Benchmarks

> Generated on 2026-05-03

## Memory Benchmarks

Performance metrics for a full migration cycle measuring memory allocation and execution time.

| Source | Destination | Time/Op | Memory/Op | Allocations/Op | Notes |
|--------|-------------|---------|-----------|----------------|-------|
| MySQL | Postgres | 1.12s | 150.05 MB | 4,599,695 | 🏆 Fastest |
| MySQL | MongoDB | 1.28s | 427.39 MB | 8,023,478 | NoSQL target |
| Postgres | MongoDB | 1.44s | 470.07 MB | 8,046,491 | NoSQL target |
| MongoDB | Postgres | 1.97s | 308.42 MB | 10,316,868 | High allocations |
| SQLite | Postgres | 2.34s | 147.96 MB | 3,548,627 | Lightweight source |
| SQLite | MongoDB | 2.62s | 387.05 MB | 7,390,540 | Embedded source |
| Postgres | MySQL | 2.82s | 339.79 MB | 4,622,353 | Balanced |
| MongoDB | MySQL | 3.36s | 455.85 MB | 10,390,066 | Memory intensive |
| MySQL | SQLite | 4.26s | 165.72 MB | 3,537,002 | SQLite bottleneck |
| Postgres | SQLite | 4.43s | 153.73 MB | 3,639,445 | SQLite bottleneck |
| MongoDB | SQLite | 4.55s | 328.57 MB | 9,743,718 | SQLite bottleneck |
| SQLite | MySQL | 5.75s | 223.18 MB | 3,487,385 | Embedded source |

## Throughput Benchmarks

Processing speed measured in rows per second.

| Source | Destination | Time/Op | Throughput | Memory/Op | Allocations/Op |
|--------|-------------|---------|------------|-----------|----------------|
| MySQL | MongoDB | 1.24s | 242,330 rows/sec ⚡ | 488.70 MB | 8,104,766 |
| Postgres | MongoDB | 1.40s | 214,752 rows/sec | 491.37 MB | 8,057,269 |
| MySQL | Postgres | 1.42s | 212,123 rows/sec | 149.73 MB | 4,598,320 |
| MongoDB | Postgres | 2.12s | 142,022 rows/sec | 315.16 MB | 10,326,367 |
| Postgres | MySQL | 2.22s | 135,937 rows/sec | 365.66 MB | 4,651,983 |
| SQLite | Postgres | 2.42s | 124,487 rows/sec | 148.50 MB | 3,547,587 |
| SQLite | MongoDB | 2.55s | 118,381 rows/sec | 387.00 MB | 7,389,593 |
| MongoDB | MySQL | 2.93s | 102,878 rows/sec | 475.12 MB | 10,408,783 |
| Postgres | SQLite | 4.06s | 74,240 rows/sec | 153.78 MB | 3,639,327 |
| MySQL | SQLite | 4.08s | 73,989 rows/sec | 165.06 MB | 3,536,729 |
| MongoDB | SQLite | 5.25s | 57,431 rows/sec | 328.99 MB | 9,743,596 |
| SQLite | MySQL | 5.82s | 51,821 rows/sec | 223.22 MB | 3,487,204 |
