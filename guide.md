# Spill — Social Media Platform API

A fully‑featured social media REST API built with **Go**, **PostgreSQL 16**, and a clean **MVC** architecture. Passwordless authentication, full‑text search, presigned asset uploads, and trigger‑maintained counters — no external cache required.

---

## Quick Start (Run, Test & Swagger Docs)

### Prerequisites

| Tool | Version / Notes |
|---|---|
| Go | `>= 1.27` |
| Docker & Docker Compose | `>= 24` (required for `testcontainers-go` unit/integration tests and the Compose stack) |
| PostgreSQL 16 (`psql`) | Only needed if running the API directly on the host without Docker Compose |

### 1. Configure Environment

```bash
cp .env.example .env
# Edit .env if needed (set strong JWT_SECRET and OTP_HMAC_KEY values >= 32 chars).
# Local disk storage (STORAGE_PROVIDER=local) works out of the box with no Supabase account.
```

### 2. Run the Project

#### Option A — Docker Compose (recommended: Postgres, Elasticsearch, Mailpit, API, Prometheus)

```bash
docker compose up -d --build
docker compose ps
```

- API server: `http://localhost:8080` (health check: `http://localhost:8080/health`)
- Mailpit web inbox (OTP emails): `http://localhost:8025`
- Prometheus metrics UI: `http://localhost:9090`
- Uploaded/seeded images are persisted in `./uploads` and served under `http://localhost:8080/uploads/media/...`

To stop the stack:

```bash
docker compose down
```

#### Option B — Run Locally with Go

1. Apply database migrations (PostgreSQL 16):

```bash
psql "$MIGRATION_DATABASE_URL" -f migrations/000001_init.up.sql
psql "$MIGRATION_DATABASE_URL" -f migrations/000002_user_soft_delete.up.sql
```

2. (Optional) Seed sample users, posts, comments, likes, and shared user/post images:

```bash
go run ./cmd/seed/main.go
# Or with Makefile / custom count / reset:
make seed
go run ./cmd/seed/main.go -users=25 -reset
```

3. Start the API server:

```bash
go run ./cmd/main.go
# or: make run
# -> Listening on :8080
```

### 3. Running the Swagger Docs UI

The interactive **Swagger UI** and OpenAPI specification are embedded directly in the Go server (`docs/embed.go`):

1. Start the server (via `docker compose up -d --build`, `go run ./cmd/main.go`, or `make run`).
2. Open **Swagger UI** in your browser:
   - **Swagger UI:** `http://localhost:8080/docs` (also accessible via `/swagger`)
   - **Raw OpenAPI 3.1.0 YAML:** `http://localhost:8080/docs/openapi.yaml`
3. To test authenticated endpoints in Swagger UI:
   - Select the `http://localhost:8080/api/v1` server in the **Servers** dropdown.
   - Run `POST /auth/request-code` -> check Mailpit (`http://localhost:8025`) -> `POST /auth/verify` (and `POST /auth/signup` if new) to get an `accessToken`.
   - Click **Authorize** (`BearerAuth`) and paste your `accessToken`.

### 4. Running Unit & Integration Tests

Unit and repository/controller/route tests use [testcontainers-go](https://github.com/testcontainers/testcontainers-go) to spin up isolated PostgreSQL 16 containers automatically (Docker daemon must be running):

```bash
go test $(go list ./... | grep -v '/tests/e2e') -race -count=1 -v
# or: make test
```

Run static checks and formatting (matching CI):

```bash
gofmt -s -w .
go vet ./...
```

### 5. Running End-to-End (E2E) Tests

E2E tests live in `tests/e2e/` behind the `e2e` build tag and run against a live migrated PostgreSQL database (`TEST_DATABASE_URL`, falling back to `DATABASE_URL` in `.env` or environment):

1. Ensure PostgreSQL is running and migrations (`000001_init.up.sql` and `000002_user_soft_delete.up.sql`) are applied (e.g. via `docker compose up -d postgres`).
2. Run the E2E suite:

```bash
go test -tags=e2e -v ./tests/e2e/...
# or: make test-e2e
```

### 6. Running Verification & Performance Benchmarks

```bash
go run ./cmd/verify/main.go
# or: make verify
```

This runs the migration round-trip (`DOWN` -> `UP`), security checks, seeds benchmark data, and saves `EXPLAIN ANALYZE` outputs to `docs/perf/`.

---

## Environment Variables

See [`.env.example`](.env.example) for every variable with placeholder values. Key groups:

| Group | Variables |
|---|---|
| **App** | `APP_ENV`, `HTTP_PORT` |
| **Database** | `DATABASE_URL` (runtime, pooler port 6543), `MIGRATION_DATABASE_URL` (migrations, port 5432) |
| **Supabase** | `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY` |
| **Storage** | `STORAGE_PROVIDER` (`local` or `supabase`), `STORAGE_LOCAL_DIR`, `STORAGE_UPLOAD_BASE_URL`, `STORAGE_BUCKET`, `STORAGE_PUBLIC_BASE_URL`, `UPLOAD_MAX_BYTES`, `UPLOAD_PENDING_TTL` |
| **Auth/JWT** | `JWT_SECRET`, `JWT_ISSUER`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `SIGNUP_TOKEN_TTL` |
| **OTP** | `OTP_HMAC_KEY`, `OTP_TTL`, `OTP_MAX_ATTEMPTS`, `OTP_RESEND_COOLDOWN` |
| **Mail** | `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, `MAILER` |
| **Search (Elasticsearch)** | `ELASTICSEARCH_URL`, `ELASTICSEARCH_API_KEY`, `ELASTICSEARCH_INDEX_PREFIX`, `ELASTICSEARCH_REFRESH_ON_WRITE` |

---

## Architecture

The system follows an **MVC** pattern with PostgreSQL as the primary data store and **Elasticsearch 8** as the primary search engine (with automatic PostgreSQL `tsvector` GIN fallback when `ELASTICSEARCH_URL` is unset). Counters and integrity rules live in PostgreSQL via triggers and constraints.

```
Client → [Recover → Logger → Auth Middleware → Router] → Controller → Service → Model/Repo → PostgreSQL
                                                           ↓
                                                        View (JSON DTO)
```

See the full architecture diagrams (SVG/PNG) in [`assets/diagrams/`](assets/diagrams/):

| Diagram | File |
|---|---|
| Requirements mindmap | `01_requirements_mindmap` |
| High‑level architecture | `02_high_level_architecture` |
| Request lifecycle | `03_request_lifecycle` |
| API gateway flow | `04_api_gateway_flow` |
| Passwordless auth flow | `05_auth_passwordless_flow` |
| Post creation flow | `06_posts_creation_flow` |
| Interactions (like) flow | `07_interactions_like_flow` |
| Asset presigned upload | `08_assets_presigned_flow` |
| Search inverted index | `09_search_inverted_index` |
| Database ER diagram | `10_database_er_diagram` |
| Data interaction overview | `11_data_interaction_overview` |

The complete system design document is at [`docs/system-design.md`](docs/system-design.md).

---

## Folder Layout

```
/cmd/main.go                 # wiring: config, db, router
/cmd/seed/main.go            # seed script for demo data
/cmd/verify/main.go          # verification & perf benchmarks
/internal
  /auth                      # JWT generation/parsing, OTP hashing, age calc
  /config                    # env loading
  /controllers               # HTTP handlers (parse → validate → service → respond)
  /db                        # pgxpool connection helper
  /elasticsearch             # Elasticsearch 8 HTTP client (indexes, bulk backfill, CRUD, search)
  /mailer                    # send OTP emails (SMTP / mailpit)
  /middleware                # logger, recover, auth (RequireAuth, OptionalAuth, RequireRole, MaxBytes)
  /models                    # domain structs + repository (SQL queries via pgx)
  /routes                    # route table → controllers (gorilla/mux router)
  /services                  # business logic (auth, posts, feed, search, assets, users, comments)
  /storage                   # object storage client (presign, head, delete)
  /testhelper                # testcontainers Postgres setup
  /views                     # response DTOs / mappers (PublicUserResponse, PrivateUserResponse, etc.)
/migrations
  000001_init.up.sql         # full schema: tables, indexes, triggers, RLS, constraints
  000001_init.down.sql       # clean rollback
/docs
  system-design.md           # full system design document
  auth.md                    # auth flow details
  openapi.yaml               # OpenAPI 3.0 specification
  traceability.md            # requirement → endpoint → test traceability matrix
  security-checklist.md      # security verification with evidence
  perf/                      # EXPLAIN ANALYZE outputs + README
  api/                       # Bruno API collection
/assets
  diagrams/                  # exported Mermaid diagrams (SVG + PNG)
/scripts
  export_diagrams.py         # script to re-export all Mermaid diagrams
.env.example                 # all env vars with placeholder values
```

---

## API Surface

| Area | Endpoints |
|---|---|
| **Auth** | `POST /auth/request-code`, `/auth/verify`, `/auth/restore`, `/auth/signup`, `/auth/refresh`, `/auth/logout` |
| **Users** | `GET /users/{username}`, `GET/PATCH/DELETE /me`, `PUT/DELETE /users/{id}/follow`, `GET /users/{id}/followers`, `/following` |
| **Posts** | `POST /posts`, `GET/PATCH/DELETE /posts/{id}`, `GET /feed`, `GET /users/{id}/posts` |
| **Interactions** | `PUT/DELETE /posts/{id}/like`, `POST /posts/{id}/share`, `GET/POST /posts/{id}/comments`, `DELETE /comments/{id}` |
| **Assets** | `POST /assets`, `POST /assets/{id}/complete`, `PUT /storage/upload/{bucket}/{key}` & `GET /uploads/{bucket}/{key}` (local provider) |
| **Search** | `GET /search?q=&type=users\|posts\|comments` |
| **Docs & System** | `GET /docs`, `GET /docs/openapi.yaml`, `GET /`, `GET /health`, `GET /metrics` |

All routes are also mounted under `/api/v1/` prefix.

Full OpenAPI spec: [`docs/openapi.yaml`](docs/openapi.yaml)

---

## Documentation

| Document | Description |
|---|---|
| [`docs/system-design.md`](docs/system-design.md) | Complete system design with Mermaid diagrams |
| [`docs/traceability.md`](docs/traceability.md) | Requirement → code → test mapping (27/27 met) |
| [`docs/security-checklist.md`](docs/security-checklist.md) | 8-point security audit with evidence |
| [`docs/perf/README.md`](docs/perf/README.md) | Query performance analysis with EXPLAIN ANALYZE |
| [`docs/openapi.yaml`](docs/openapi.yaml) | OpenAPI 3.0 specification |
| [`docs/auth.md`](docs/auth.md) | Authentication flow documentation |
| [`docs/api/`](docs/api/) | Bruno API collection with chained auth flow |
| [`REMAINING_TASKS.md`](REMAINING_TASKS.md) | Full-stack class project roadmap and remaining tasks |

---

## License

See repository for license details.
