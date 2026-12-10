#!/bin/sh
set -e

if [ "$(id -u)" -ne 0 ]; then
    exec "$@"
fi

if [ "${STORAGE_PROVIDER:-local}" = "supabase" ]; then
    exec su-exec appuser:appuser "$@"
fi

upload_dir="${STORAGE_LOCAL_DIR:-/app/uploads}"
mkdir -p "$upload_dir"

owner_uid="$(stat -c '%u' "$upload_dir")"
owner_gid="$(stat -c '%g' "$upload_dir")"

if [ "$owner_uid" -eq 0 ]; then
    chown -R appuser:appuser "$upload_dir"
    exec su-exec appuser:appuser "$@"
fi

exec su-exec "${owner_uid}:${owner_gid}" "$@"
