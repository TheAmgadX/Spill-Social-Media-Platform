# Spill API k6 Performance & Load Test Report

## 1. Overview & Test Setup
This report documents end-to-end HTTP performance and concurrency load testing for **Spill Social Media Platform** using **Grafana k6** against `http://localhost:8080/api/v1` (and `http://localhost:8080` for root/system routes), backed by seeded users (`user_00005` onward, `SAMPLE_USERS=60`) and HS256 JWT tokens (`spill-api`)[cite: 11, 12, 14, 15, 17].

Two test suites were executed:
* **Performance Test (`performance.js`):** Single virtual user (`vus: 1`, `per-vu-iterations`) running `20` iterations across system, auth, user profile, feed, search, post/comment/like/share/repost/hide/restore, block, feedback, and history endpoints[cite: 12, 14].
* **Load Test (`load.js`):** Ramping virtual users (`ramping-vus`) with a **90% readers / 10% writers** workload across three peak levels: **PEAK=20**, **PEAK=100**, and **PEAK=200**[cite: 11, 17, 18, 19].

---

## 2. Executive Summary Across Runs

| Run / Profile | VUs (`max`) | Total Requests | Throughput (`req/s`) | Checks Passed / Failed | `http_req_duration` `avg` | `http_req_duration` `med` | `http_req_duration` `p(95)` | `http_req_duration` `max` |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `performance-results-main.json` | 1 | 925 | 4.76 | 865 / 0 | 205.18 ms | 8.97 ms | 1,076.95 ms | 1,465.60 ms |
| `load-results-20-main.json` (PEAK=20) | 20 | 6,495 | 21.50 | 6,435 / 0 | 57.79 ms | 13.07 ms | 327.01 ms | 1,760.89 ms |
| `load-results-100-main.json` (PEAK=100) | 100 | 31,862 | 102.72 | 31,802 / 0 | 55.10 ms | 9.41 ms | 350.04 ms | 2,031.00 ms |
| `load-results-200-main.json` (PEAK=200) | 200 | 38,341 | 127.11 | 38,281 / 0 | 499.43 ms | 7.27 ms | 691.31 ms | 34,632.88 ms |

* **Functional Check Reliability:** Across all four valid summary files (`performance-results-main.json` and all three load runs), **100% of recorded checks passed (`0` failures)**[cite: 11, 14, 18, 19].
* **Throughput Scaling:** Request throughput scaled from **4.76 req/s** (1 VU performance run) up to **21.50 req/s** (PEAK=20), **102.72 req/s** (PEAK=100), and **127.11 req/s** (PEAK=200), with `data_received` reaching **251.54 MB** (~833.95 KB/s) at PEAK=200[cite: 11, 14, 18, 19].

---

## 3. Performance Test Breakdown (`performance-results-main.json`)
In the 20-iteration single-user run (`925` total requests, `865` check passes, `0` fails), median (`med`) response times for almost all read and utility endpoints stayed under **20 ms**[cite: 14].

### Notable Endpoint Latencies (ms)
| Endpoint | `avg` | `med` | `p(95)` | `max` | Target Threshold |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `feed` | 9.48 ms | 9.07 ms | 11.96 ms | 12.16 ms | `p(95)<700` |
| `get_profile` | 6.10 ms | 6.04 ms | 9.76 ms | 10.03 ms | `p(95)<500` |
| `get_post` | 11.70 ms | 7.91 ms | 25.85 ms | 27.91 ms | `p(95)<500` |
| `search_posts` | 9.78 ms | 8.01 ms | 19.18 ms | 20.08 ms | `p(95)<1000` |
| `search_users` | 80.99 ms | 15.91 ms | 95.45 ms | 1,288.68 ms | `p(95)<1000` |
| `create_post` | 645.43 ms | 681.39 ms | 1,052.58 ms | 1,443.20 ms | `p(95)<800` |
| `create_comment` | 667.39 ms | 615.46 ms | 1,321.77 ms | 1,435.93 ms | `p(95)<800` |
| `patch_me` | 662.32 ms | 748.38 ms | 1,084.56 ms | 1,205.79 ms | `p(95)<700` |
| `update_post` | 1,136.66 ms | 1,073.82 ms | 1,323.93 ms | 1,465.60 ms | `p(95)<700` |
| `delete_post` | 1,060.20 ms | 1,051.31 ms | 1,121.34 ms | 1,270.08 ms | `p(95)<700` |
| `delete_comment` | 1,059.94 ms | 1,024.53 ms | 1,197.43 ms | 1,374.02 ms | `p(95)<700` |
| `restore_post` | 1,065.13 ms | 1,041.36 ms | 1,218.00 ms | 1,257.67 ms | `p(95)<1500` |
| `unrepost` | 1,071.27 ms | 1,054.27 ms | 1,203.78 ms | 1,236.99 ms | `p(95)<1500` |

* **Key Observation:** Even under single-user execution, write/mutation routes (`create_post`, `create_comment`, `patch_me`, `update_post`, `delete_post`, `delete_comment`, `restore_post`, `unrepost`) showed noticeably higher latency (~645 ms to ~1,137 ms average) than read endpoints (~3 ms to ~23 ms average), with several write/update/delete endpoints exceeding their `p(95)` target thresholds in this run[cite: 14].

---

## 4. Load Test Comparison (`PEAK=20`, `PEAK=100`, `PEAK=200`)

### Key Endpoint Latency Across Load Levels (`avg` / `p(95)` in ms)
| Endpoint | PEAK=20 (`avg` / `p(95)`) | PEAK=100 (`avg` / `p(95)`) | PEAK=200 (`avg` / `p(95)`) |
| :--- | :---: | :---: | :---: |
| `feed` | 20.86 / 41.76 ms | 18.21 / 35.97 ms | 691.09 / 33.45 ms (`max`: 33,901.22 ms) |
| `get_profile` | 9.08 / 18.30 ms | 12.34 / 26.04 ms | 869.29 / 30.18 ms (`max`: 33,885.69 ms) |
| `user_posts` | 17.46 / 34.83 ms | 12.88 / 30.59 ms | 12.71 / 37.53 ms |
| `get_post` | 11.07 / 24.21 ms | 9.60 / 26.27 ms | 8.72 / 25.33 ms |
| `list_comments` | 12.34 / 22.74 ms | 12.24 / 26.74 ms | 18.60 / 28.16 ms |
| `followers` | 15.60 / 31.46 ms | 13.70 / 25.10 ms | 1,032.91 / 39.13 ms (`max`: 33,045.48 ms) |
| `following` | 14.86 / 32.69 ms | 10.77 / 25.38 ms | 10.93 / 42.34 ms |
| `search_users` | 23.12 / 45.33 ms | 17.17 / 38.94 ms | 952.11 / 44.68 ms (`max`: 33,851.14 ms) |
| `search_posts` | 17.56 / 34.39 ms | 11.06 / 25.02 ms | 440.22 / 21.64 ms (`max`: 33,838.53 ms) |
| `create_post` | 556.90 / 978.47 ms | 549.58 / 1,002.05 ms | 1,489.16 / 1,052.62 ms (`max`: 33,403.76 ms) |
| `create_comment` | 605.25 / 1,016.88 ms | 586.32 / 1,013.56 ms | 770.33 / 358.82 ms (`max`: 33,937.74 ms) |
| `like` | 18.04 / 30.27 ms | 23.72 / 64.58 ms | 29.46 / 102.72 ms |
| `share` | 13.13 / 25.24 ms | 22.70 / 72.00 ms | 274.30 / 60.47 ms |

### Load Test Takeaways
1. **Smooth Scaling Up to 100 VUs:** Moving from `PEAK=20` to `PEAK=100` nearly **5x'd request volume** (`6,495` to `31,862` requests) while keeping `p(95)` nearly flat (`327.01 ms` to `350.04 ms`) and `med` under `10 ms` (`9.41 ms`)[cite: 18, 19].
2. **Tail Latency Spikes at 200 VUs:** At `PEAK=200`, median (`med`) latency stayed fast (`7.27 ms`) and `p(95)` for many read endpoints remained low (`21–45 ms`), but multi-second tail spikes (`max` around `33,000–34,633 ms`) pushed averages up on several endpoints (`create_post` avg `1,489.16 ms`, `followers` avg `1,032.91 ms`, `search_users` avg `952.11 ms`, `get_profile` avg `869.29 ms`, `feed` avg `691.09 ms`)[cite: 11].
3. **Write Endpoints Remain the Bottleneck:** `create_post` and `create_comment` consistently sit in the hundreds of milliseconds (`~550–605 ms` avg at 20–100 VUs, climbing further at 200 VUs) compared to single-digit/low-double-digit millisecond reads[cite: 11, 18, 19].

---

## 5. Notes, Exclusions & Data Caveats
* **Excluded / Optional Flows:** Per test scope, `POST /assets` (requires Supabase storage unless `-e INCLUDE_ASSETS=1`), email-code-dependent flows (`POST /auth/signup`, `POST /auth/restore`), destructive account deletion (`DELETE /me`), and `POST /assets/{id}/complete` were not run by default[cite: 12, 16].
* **`performance-results.json` Anomaly:** `performance-results.json` (`60` requests, `vus_max: 1`) recorded `0` checks and `0`s across endpoint duration metrics; `performance-results-main.json` (`925` requests, `865` passed checks) provides the complete performance run dataset[cite: 13, 14].
* **Local Environment Context:** Results reflect local execution against `localhost:8080` and should be interpreted as relative baseline/stress measurements for regression tracking.
