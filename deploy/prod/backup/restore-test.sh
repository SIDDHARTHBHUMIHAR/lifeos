#!/bin/sh
# Weekly proof that backups restore (SOP §17): decrypt the newest dump, restore it into a
# throwaway database on the same server, check it, drop it. The result goes to
# /backups/last-restore-test, which the healthcheck reads.
set -u
result=/backups/last-restore-test
metric() { # 1 = the newest backup restored, 0 = it didn't (alert RestoreTestFailed)
  mkdir -p /backups/metrics
  printf '# HELP lifeos_restore_test_ok Whether the last weekly restore test passed.\n# TYPE lifeos_restore_test_ok gauge\nlifeos_restore_test_ok %s\n' "$1" > /backups/metrics/restore.prom.tmp
  chmod 755 /backups/metrics && chmod 644 /backups/metrics/restore.prom.tmp
  mv /backups/metrics/restore.prom.tmp /backups/metrics/restore.prom
}
fail() { echo "FAILED $(date -Iseconds) $*" > "$result"; metric 0; echo "restore test FAILED: $*" >&2; exit 1; }
: "${BACKUP_IDENTITY:?BACKUP_IDENTITY (age private key) is not set}"
latest=$(printf '%s\n' /backups/db/lifeos-*.dump.age | sort | tail -1)
[ -f "$latest" ] || fail "no encrypted backup found"

id=$(mktemp); trap 'rm -f "$id" /tmp/restore-test.dump' EXIT
printf '%s\n' "$BACKUP_IDENTITY" > "$id"
age -d -i "$id" -o /tmp/restore-test.dump "$latest" || fail "can't decrypt $(basename "$latest")"

db=lifeos_restore_test
psql -h postgres -U lifeos -d postgres -qc "DROP DATABASE IF EXISTS $db" -c "CREATE DATABASE $db" >/dev/null || fail "can't create the test database"
if ! pg_restore -h postgres -U lifeos -d "$db" --no-owner --exit-on-error /tmp/restore-test.dump; then
  psql -h postgres -U lifeos -d postgres -qc "DROP DATABASE IF EXISTS $db" >/dev/null
  fail "pg_restore of $(basename "$latest") failed"
fi
counts=$(psql -h postgres -U lifeos -d "$db" -Atc "SELECT 'users=' || (SELECT count(*) FROM users) || ' tasks=' || (SELECT count(*) FROM tasks) || ' migrations=' || (SELECT max(version_id) FROM goose_db_version)") || counts="(couldn't count)"
psql -h postgres -U lifeos -d postgres -qc "DROP DATABASE $db" >/dev/null
echo "OK $(date -Iseconds) $(basename "$latest") $counts" > "$result"
metric 1
chown "${HOST_UID:-1000}:${HOST_GID:-1000}" "$result"
echo "restore test ok: $(basename "$latest") $counts"
