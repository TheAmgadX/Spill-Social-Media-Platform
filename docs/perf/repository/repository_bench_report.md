# Repository Layer Performance Benchmark Report (`internal/models`)

## 1. Overview & Purpose
This report summarizes baseline micro-benchmark results for the PostgreSQL repository layer (`internal/models`) in **Spill Social Media Platform**. These benchmarks isolate database query execution, row scanning, and Go struct allocation costs across core read and write operations without HTTP server overhead.

---

## 2. Test Environment & Configuration
* **Package:** `github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models`
* **Command:** `go test -v -run='^$' -bench=. -benchmem -benchtime=500ms ./internal/models`
* **OS / Architecture:** Windows (`amd64`)
* **CPU:** Intel Core i7-7500U @ 2.70 GHz
* **Database:** PostgreSQL 16 via `testcontainers-go` (Docker Desktop, ~1,963 MB allocated RAM)
* **Total Suite Duration:** 14.196s

---

## 3. Benchmark Results

### Read Operations
| Operation | Iterations (`N`) | Latency (`ns/op`) | Latency (`ms/op`) | Memory (`B/op`) | Allocations (`allocs/op`) |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `GetFeed_FirstPage` | 175 | 3,710,447 | 3.71 ms | 25,279 B | 319 |
| `GetFeed_KeysetPage` | 241 | 2,372,059 | 2.37 ms | 25,289 B | 322 |
| `GetUserPosts` | 424 | 1,437,451 | 1.44 ms | 25,248 B | 319 |
| `GetPostByID` | 457 | 1,153,260 | 1.15 ms | 3,793 B | 58 |
| `GetCommentsByPostID` | 966 | 563,131 | 0.56 ms | 1,674 B | 27 |
| `GetFollowers` | 868 | 581,802 | 0.58 ms | 2,767 B | 31 |
| `SearchPosts` | 187 | 3,400,098 | 3.40 ms | 25,481 B | 339 |
| `SearchUsers` | 712 | 825,615 | 0.83 ms | 1,457 B | 21 |

### Write Operations
| Operation | Iterations (`N`) | Latency (`ns/op`) | Latency (`ms/op`) | Memory (`B/op`) | Allocations (`allocs/op`) |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `CreatePost` | 180 | 3,299,808 | 3.30 ms | 5,340 B | 89 |
| `LikeAndUnlikePost` | 433 | 1,286,297 | 1.29 ms | 350 B | 10 |
| `CreateAndSoftDeleteComment` | 272 | 2,333,712 | 2.33 ms | 3,028 B | 48 |

---

## 4. Key Findings & Analysis

1. **Keyset Pagination Outperforms First-Page Feed Queries:**
   `GetFeed_KeysetPage` (~2.37 ms/op) runs **~36% faster** than `GetFeed_FirstPage` (~3.71 ms/op) while allocating virtually the same memory (~25.3 KB/op), confirming that cursor/keyset pagination scales efficiently for timeline scrolling.
2. **Low-Latency Single-Entity & Lookup Queries:**
   Targeted lookups—`GetCommentsByPostID` (~0.56 ms), `GetFollowers` (~0.58 ms), and `SearchUsers` (~0.83 ms)—execute in under 1 ms per operation with minimal heap allocations (21–31 allocs/op).
3. **Feed & Full-Text Search Hydration Cost:**
   Multi-row post queries (`GetFeed_FirstPage` at ~3.71 ms and `SearchPosts` at ~3.40 ms) represent the highest read latency and memory footprint (~25.2–25.5 KB/op, ~319–339 allocs/op) due to multi-row joins, engagement metadata hydration, and slice allocations.
4. **Lean Write Paths:**
   * `LikeAndUnlikePost` executes two database round-trips (insert + delete) in ~1.29 ms/op with only 350 B/op (10 allocs/op).
   * `CreatePost` averages ~3.30 ms/op (~5.3 KB/op), and `CreateAndSoftDeleteComment` averages ~2.33 ms/op across two write statements (~3.0 KB/op).

---

## 5. Notes & Caveats
* **Container & Loopback Overhead:** Benchmarks ran against an ephemeral PostgreSQL 16 Docker container on Windows (`testcontainers-go`), so absolute latency includes local container networking overhead. Values should be used as a baseline for relative query comparisons and regression tracking rather than bare-metal production limits.
* **Benchmark Harness Fixes Applied:**
  * Updated `createBenchUser` in `internal/models/repository_bench_test.go` to generate short alphanumeric usernames (`u` + 6 hex characters) to satisfy the `users_username_format` database check constraint.
  * Added a bounds check in `SearchUsers` prior to slicing the username prefix to prevent out-of-range panics on shorter usernames.
