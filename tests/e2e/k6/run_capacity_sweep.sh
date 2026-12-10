#!/usr/bin/env bash
set -euo pipefail

# Automated per-endpoint capacity sweep + 1000-user simulation with automatic seed & cleanup.
#
# Usage:
#   ./tests/e2e/k6/run_capacity_sweep.sh
#   DURATION_SEC=60 ./tests/e2e/k6/run_capacity_sweep.sh
#   ENDPOINTS="feed,get_profile,create_post,like" DURATION_SEC=30 ./tests/e2e/k6/run_capacity_sweep.sh

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
cd "${ROOT_DIR}"

USER_MIGRATION_DATABASE_URL="${MIGRATION_DATABASE_URL:-}"
USER_ELASTICSEARCH_URL="${ELASTICSEARCH_URL:-}"
USER_BASE_URL="${BASE_URL:-}"
USER_ROOT_URL="${ROOT_URL:-}"
USER_JWT_SECRET="${JWT_SECRET:-}"
USER_JWT_ISSUER="${JWT_ISSUER:-}"

if [[ -f ".env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source ".env"
  set +a
fi

[[ -n "${USER_MIGRATION_DATABASE_URL}" ]] && MIGRATION_DATABASE_URL="${USER_MIGRATION_DATABASE_URL}"
[[ -n "${USER_ELASTICSEARCH_URL}" ]] && ELASTICSEARCH_URL="${USER_ELASTICSEARCH_URL}"
[[ -n "${USER_BASE_URL}" ]] && BASE_URL="${USER_BASE_URL}"
[[ -n "${USER_ROOT_URL}" ]] && ROOT_URL="${USER_ROOT_URL}"
[[ -n "${USER_JWT_SECRET}" ]] && JWT_SECRET="${USER_JWT_SECRET}"
[[ -n "${USER_JWT_ISSUER}" ]] && JWT_ISSUER="${USER_JWT_ISSUER}"

BASE_URL="${BASE_URL:-http://localhost:8080/api/v1}"
ROOT_URL="${ROOT_URL:-http://localhost:8080}"
MIGRATION_DATABASE_URL="${MIGRATION_DATABASE_URL:-postgres://postgres:spill_password@localhost:5432/spill?sslmode=disable}"
export MIGRATION_DATABASE_URL BASE_URL ROOT_URL

K6_AUTH_ENV=()
if [[ -n "${JWT_SECRET:-}" ]]; then
  K6_AUTH_ENV+=(-e "JWT_SECRET=${JWT_SECRET}")
fi
if [[ -n "${JWT_ISSUER:-}" ]]; then
  K6_AUTH_ENV+=(-e "JWT_ISSUER=${JWT_ISSUER}")
fi

DURATION_SEC="${DURATION_SEC:-30}"
RPS_STEPS="${RPS_STEPS:-}"
SAMPLE_USERS="${SAMPLE_USERS:-1000}"

SEED_USERS="${SEED_USERS:-1000}"
SEED_POSTS_PER_USER="${SEED_POSTS_PER_USER:-10}"
SEED_LIKES_PER_POST="${SEED_LIKES_PER_POST:-10}"
SEED_COMMENTS_PER_POST="${SEED_COMMENTS_PER_POST:-5}"
SEED_SHARES_PER_USER="${SEED_SHARES_PER_USER:-5}"
SEED_FOLLOWS_PER_USER="${SEED_FOLLOWS_PER_USER:-5}"
SEED_NOTIFICATIONS_PER_USER="${SEED_NOTIFICATIONS_PER_USER:-5}"

RUN_MIXED_SIMULATION="${RUN_MIXED_SIMULATION:-1}"
KEEP_SEED_DATA="${KEEP_SEED_DATA:-0}"
OUT_DIR="${OUT_DIR:-${ROOT_DIR}/docs/perf/k6/capacity}"

DEFAULT_ENDPOINTS="health,feed,get_profile,user_posts,get_post,list_comments,followers,following,search_users,search_posts,search_comments,get_me,notifications,unread_count,like,share,create_post,create_comment,update_post,patch_me,follow,repost,hide_post,feedback,delete_comment,delete_post"
ENDPOINTS="${ENDPOINTS:-${DEFAULT_ENDPOINTS}}"

if ! command -v k6 >/dev/null 2>&1; then
  echo "Error: k6 is not installed or not in PATH." >&2
  exit 1
fi

if ! curl -sf "${ROOT_URL}/health" >/dev/null 2>&1; then
  echo "Error: API is not reachable at ${ROOT_URL}/health. Start the backend first (e.g. docker compose up -d)." >&2
  exit 1
fi

mkdir -p "${OUT_DIR}"

cleanup() {
  if [[ "${KEEP_SEED_DATA}" == "1" ]]; then
    echo "[cleanup] KEEP_SEED_DATA=1 set; skipping database cleanup."
    return
  fi
  echo ""
  echo "[cleanup] Removing all seeded and test-generated data..."
  go run ./cmd/seed/main.go -clean || echo "[cleanup] Warning: cleanup encountered an error." >&2
}
trap cleanup EXIT

echo "[1/4] Seeding ${SEED_USERS} users (${SEED_POSTS_PER_USER} posts/user, ${SEED_COMMENTS_PER_POST} comments/post, ${SEED_LIKES_PER_POST} likes/post, ${SEED_SHARES_PER_USER} shares/user)..."
go run ./cmd/seed/main.go \
  -users "${SEED_USERS}" \
  -posts-per-user "${SEED_POSTS_PER_USER}" \
  -likes-per-post "${SEED_LIKES_PER_POST}" \
  -comments-per-post "${SEED_COMMENTS_PER_POST}" \
  -shares-per-user "${SEED_SHARES_PER_USER}" \
  -follows-per-user "${SEED_FOLLOWS_PER_USER}" \
  -notifications-per-user "${SEED_NOTIFICATIONS_PER_USER}" \
  -reset

IFS=',' read -r -a EP_LIST <<< "${ENDPOINTS}"
echo "[2/4] Running per-endpoint stress sweep (${DURATION_SEC}s/endpoint, steps=${RPS_STEPS:-auto read/write}) across ${#EP_LIST[@]} endpoints..."

for ep in "${EP_LIST[@]}"; do
  ep="$(echo "${ep}" | xargs)"
  [[ -z "${ep}" ]] && continue

  echo ""
  echo "--> Stress testing endpoint: ${ep} (${DURATION_SEC}s)"
  result_file="${OUT_DIR}/stress-${ep}.json"

  K6_RPS_ARG=()
  if [[ -n "${RPS_STEPS}" ]]; then
    K6_RPS_ARG+=(-e "RPS_STEPS=${RPS_STEPS}")
  fi

  # k6 exits non-zero if an abortOnFail crash threshold triggers; capture it so the sweep continues.
  set +e
  k6 run \
    -e BASE_URL="${BASE_URL}" \
    -e ROOT_URL="${ROOT_URL}" \
    ${K6_AUTH_ENV[@]+"${K6_AUTH_ENV[@]}"} \
    -e SAMPLE_USERS="${SAMPLE_USERS}" \
    -e ENDPOINT="${ep}" \
    -e DURATION_SEC="${DURATION_SEC}" \
    ${K6_RPS_ARG[@]+"${K6_RPS_ARG[@]}"} \
    -e RESULT_FILE="${result_file}" \
    "${SCRIPT_DIR}/stress-endpoint.js"
  k6_exit=$?
  set -e

  if [[ ${k6_exit} -ne 0 ]]; then
    echo "[sweep] Endpoint ${ep} exited with code ${k6_exit} (threshold breached or crashed)."
  fi

  # Verify API recovered before testing the next endpoint.
  recovered=0
  for _ in $(seq 1 10); do
    if curl -sf "${ROOT_URL}/health" >/dev/null 2>&1; then
      recovered=1
      break
    fi
    sleep 1
  done
  if [[ ${recovered} -ne 1 ]]; then
    echo "Error: API failed to recover at ${ROOT_URL}/health after testing ${ep}. Aborting sweep." >&2
    exit 1
  fi
done

if [[ "${RUN_MIXED_SIMULATION}" == "1" ]]; then
  echo ""
  echo "[3/4] Running 1000-user mixed-behavior load simulation (load.js)..."
  set +e
  k6 run \
    -e BASE_URL="${BASE_URL}" \
    -e ROOT_URL="${ROOT_URL}" \
    ${K6_AUTH_ENV[@]+"${K6_AUTH_ENV[@]}"} \
    -e SAMPLE_USERS="${SAMPLE_USERS}" \
    -e PEAK="${SEED_USERS}" \
    -e RAMP_STEP="10s" \
    -e RAMP_PEAK="15s" \
    -e HOLD_DURATION="20s" \
    --summary-export="${OUT_DIR}/load-1000-users.json" \
    "${SCRIPT_DIR}/load.js"
  set -e
else
  echo "[3/4] Skipping mixed-behavior simulation (RUN_MIXED_SIMULATION=0)."
fi

echo ""
echo "[4/4] Generating capacity report..."
python3 "${SCRIPT_DIR}/summarize_capacity.py" \
  "${OUT_DIR}" \
  --out-json "${OUT_DIR}/capacity-summary.json" \
  --out-md "${OUT_DIR}/capacity-report.md"

echo ""
echo "Capacity sweep complete. Report written to ${OUT_DIR}/capacity-report.md"
