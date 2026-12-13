#!/usr/bin/env bash
# Restore a LifeOS backup into this installation (docs/operations.md, docs/self-hosting.md).
#   ./restore.sh backups/db/lifeos-2026-12-13.dump.age
# Replaces the current database contents. Uploaded files are copied back without overwriting.
# Encrypted backups (.age) are decrypted inside the backup container with BACKUP_IDENTITY from
# .env and streamed straight into pg_restore: no plain copy is written to disk.
set -euo pipefail
cd "$(dirname "$0")"
dump=${1:?usage: restore.sh backups/db/<file>.dump.age}
[[ -f $dump ]] || { echo "no such file: $dump" >&2; exit 1; }
P="docker compose" # reads ./.env, including COMPOSE_FILE for public installs
project=$(grep -E '^LIFEOS_PROJECT=' .env | cut -d= -f2- || true)
project=${project:-lifeos-prod}

# The backup container sees ./backups as /backups; restore from there.
name=$(basename "$dump")
if [[ $(cd "$(dirname "$dump")" && pwd) != "$PWD/backups/db" ]]; then
  cp "$dump" "backups/db/$name"
fi

echo "This replaces ALL data in the database with $name."
if [[ ${FORCE:-} != 1 ]]; then
  read -r -p "Type 'restore' to continue: " answer
  [[ $answer == restore ]] || { echo "cancelled"; exit 1; }
fi

decrypt() { # writes the plain dump to stdout
  if [[ $name == *.age ]]; then
    # shellcheck disable=SC2016 # the script runs (and expands) inside the container
    $P exec -T backup sh -c 'id=$(mktemp) && printf "%s\n" "$BACKUP_IDENTITY" > "$id" && age -d -i "$id" "/backups/db/$1"; rc=$?; rm -f "$id"; exit $rc' sh "$name"
  else
    cat "backups/db/$name" # a plain dump from before backups were encrypted
  fi
}

$P stop api worker
decrypt | $P exec -T postgres pg_restore -U lifeos -d lifeos --clean --if-exists --no-owner --single-transaction
if [[ -d backups/uploads.age ]]; then
  # Decrypt missing uploaded files back into the uploads volume, owned by the API's user.
  # shellcheck disable=SC2016 # the script runs (and expands) inside the container
  $P run --rm --no-deps -v "${project}_uploads:/restore-into" --entrypoint sh backup -c '
    id=$(mktemp) && printf "%s\n" "$BACKUP_IDENTITY" > "$id"
    (cd /backups/uploads.age && find . -type f -name "*.age") | while read -r f; do
      out="/restore-into/${f%.age}"
      [ -f "$out" ] || { mkdir -p "$(dirname "$out")" && age -d -i "$id" -o "$out" "/backups/uploads.age/$f"; }
    done
    rm -f "$id"; chown -R 65532:65532 /restore-into'
fi
$P start api worker
echo "restored $name"
