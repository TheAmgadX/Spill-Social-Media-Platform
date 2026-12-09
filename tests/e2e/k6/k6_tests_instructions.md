SPILL k6 TESTS v2 (performance + load, now also covers hide, repost, block, feedback, history, deleted posts, restore)

FILES
  common.js       helpers (creates login tokens for seeded users, sends requests)
  performance.js  one user calls every endpoint ~20 times, measures each endpoint's speed
  load.js         many users at once (default up to 100), 90% readers / 10% writers, about 5 minutes

BEFORE YOU RUN
  1. Install k6:   winget install k6 --source winget      (then open a NEW black window and run: k6 version)
  2. Start the backend: in the project folder run:  docker compose up
     and check http://localhost:8080/health says "healthy".
  3. Seed 1000 users (in the project folder, a second black window):
        set MIGRATION_DATABASE_URL=postgres://postgres:spill_password@localhost:5432/spill?sslmode=disable
        go run ./cmd/seed/main.go -users 1000 -reset
     It ends with: "Seed completed successfully for 1000 users."
     (-reset empties the tables first, so your earlier test accounts disappear.)

RUN (in the black window, inside THIS folder)
  Performance:  k6 run --summary-export=performance-results.json performance.js
  Load (light first):  k6 run -e PEAK=20 --summary-export=load-results-20.json load.js
  Load (default 100):  k6 run --summary-export=load-results-100.json load.js
  Load (heavy):        k6 run -e PEAK=200 --summary-export=load-results-200.json load.js

SETTINGS you can change with -e NAME=value
  BASE_URL (default http://localhost:8080/api/v1)   ROOT_URL (default http://localhost:8080)
  JWT_SECRET (default = the dev secret from docker-compose.yml)   JWT_ISSUER (default spill-api)
  SAMPLE_USERS (default 60)   ITERATIONS (performance, default 20)   PEAK (load, default 100)

NOT TESTED BY DEFAULT (and why)
  POST /assets - needs Supabase storage (add -e INCLUDE_ASSETS=1 to try it anyway)
  POST /auth/signup and POST /auth/restore - need a real emailed code
  DELETE /me - deletes the account (destructive)
  POST /assets/{id}/complete - needs a real file in Supabase storage
