#!/usr/bin/env bash
# Restore a LifeOS backup into the production stack.
#   deploy/prod/restore.sh deploy/prod/backups/db/lifeos-2026-12-13.dump
# Replaces the current database contents. Uploaded files are copied back without overwriting.
set -euo pipefail
cd "$(dirname "$0")"
dump=${1:?usage: restore.sh <path to .dump>}
[[ -f $dump ]] || { echo "no such file: $dump" >&2; exit 1; }
P="docker compose" # reads ./.env, including COMPOSE_FILE for public installs
project=$(grep -E '^LIFEOS_PROJECT=' .env | cut -d= -f2- || true)
project=${project:-lifeos-prod}

echo "This replaces ALL data in the production database with $(basename "$dump")."
if [[ ${FORCE:-} != 1 ]]; then
  read -r -p "Type 'restore' to continue: " answer
  [[ $answer == restore ]] || { echo "cancelled"; exit 1; }
fi

$P stop api worker
# The dump goes in over stdin; --clean drops existing objects first.
$P exec -T postgres pg_restore -U lifeos -d lifeos --clean --if-exists --no-owner --single-transaction < "$dump"
if [[ -d backups/uploads ]]; then
  docker run --rm -v "${project}_uploads:/uploads" -v "$PWD/backups/uploads:/restore:ro" postgres:16-alpine \
    sh -c '(cd /restore && find . -type f) | while read -r f; do
      [ -f "/uploads/$f" ] || { mkdir -p "/uploads/$(dirname "$f")" && cp -p "/restore/$f" "/uploads/$f"; }
    done && chown -R 65532:65532 /uploads' # copy only missing files; owned by the API's user
fi
$P start api worker
echo "restored $(basename "$dump")"
