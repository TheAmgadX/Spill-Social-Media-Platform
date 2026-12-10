SPILL k6 TESTS (performance + load + per-endpoint breaking-point capacity sweep)

FILES
  common.js              helpers (batch user/post/comment loading, JWT creation, request tagging)
  performance.js         one user calls every endpoint ~20 times, measures baseline speed
  load.js                many users at once (90% readers / 10% writers), supports PEAK=1000
  stress-endpoint.js     steps up open-loop req/s over 30s or 60s to find max healthy & crash req/s
  run_capacity_sweep.sh  seeds 1000 users + posts/comments/likes/shares/notifications, sweeps all endpoints, runs 1000-user simulation, generates report, and cleans up all seeded data
  summarize_capacity.py  aggregates stress-*.json files into capacity-report.md + user capacity estimate

BEFORE YOU RUN
  1. Install k6 (and python3 for summary report).
  2. Start the backend:
       docker compose up -d
     and check http://localhost:8080/health returns "healthy".

AUTOMATIC FULL CAPACITY SWEEP (RECOMMENDED)
  Runs 30s per endpoint (or 60s), seeds 1000 users + realistic volume, simulates 1000 users,
  prints per-endpoint max req/s + crash req/s + estimated active users, and deletes all seeded data afterwards:
    make test-capacity         (30 seconds per endpoint)
    make test-capacity-60s     (60 seconds per endpoint)

  Customize with env vars:
    ENDPOINTS="feed,get_profile,create_post,like" DURATION_SEC=30 ./tests/e2e/k6/run_capacity_sweep.sh
    RPS_STEPS="50,100,200,400,800,1200" DURATION_SEC=60 ./tests/e2e/k6/run_capacity_sweep.sh
    SEED_POSTS_PER_USER=100 ./tests/e2e/k6/run_capacity_sweep.sh

MANUAL SEED / RUN / CLEANUP
  Seed 1000 users:
    export MIGRATION_DATABASE_URL="postgres://postgres:spill_password@localhost:5432/spill?sslmode=disable"
    go run ./cmd/seed/main.go -users 1000 -posts-per-user 10 -likes-per-post 10 -comments-per-post 5 -shares-per-user 5 -reset
  Single-endpoint stress (30s or 60s):
    k6 run -e ENDPOINT=feed -e DURATION_SEC=30 tests/e2e/k6/stress-endpoint.js
    k6 run -e ENDPOINT=create_post -e DURATION_SEC=60 -e RPS_STEPS=25,50,100,200,400,800 tests/e2e/k6/stress-endpoint.js
  1000-user mixed load test:
    k6 run -e PEAK=1000 -e SAMPLE_USERS=1000 tests/e2e/k6/load.js
  Remove all seeded & test data afterwards:
    go run ./cmd/seed/main.go -clean
    (or: make seed-clean)

NOT TESTED BY DEFAULT (and why)
  POST /assets - needs Supabase storage or local signed upload flow (add -e INCLUDE_ASSETS=1 in performance.js)
  POST /auth/signup and POST /auth/restore - need a real emailed OTP code
  DELETE /me - deletes the test account (destructive)
  POST /assets/{id}/complete - needs an uploaded file in storage
