#!/bin/sh
# Nightly LifeOS backup (runs in the `backup` service). Everything is encrypted with age to
# BACKUP_RECIPIENT (a public key); only BACKUP_IDENTITY (the private key, kept in .env) can
# decrypt, so the backup files alone reveal nothing. Writes to /backups:
#   db/lifeos-YYYY-MM-DD.dump.age  pg_dump custom format; 7 daily + 4 weekly (Sundays) kept
#   uploads.age/<file>.age         uploaded files; never modified, so only new ones are added and
#                                  nothing is deleted here (survives accidental deletes)
#   last-success                   timestamp checked by the service's healthcheck
set -eu
umask 077
: "${BACKUP_RECIPIENT:?BACKUP_RECIPIENT (age public key) is not set}"
mkdir -p /backups/db /backups/uploads.age
stamp=$(date +%Y-%m-%d)
tmp="/backups/db/.lifeos-$stamp.dump.tmp"
out="/backups/db/lifeos-$stamp.dump.age"
trap 'rm -f "$tmp" "$out.tmp"' EXIT # never leave a plain or partial dump behind

pg_dump -h postgres -U lifeos -d lifeos --format=custom --compress=6 --no-owner --file="$tmp"
pg_restore --list "$tmp" >/dev/null # refuse to keep a dump that doesn't read back
age -r "$BACKUP_RECIPIENT" -o "$out.tmp" "$tmp"
rm -f "$tmp"
mv "$out.tmp" "$out"

# Uploaded files, encrypted one by one; only files not yet in the backup are processed.
(cd /uploads && find . -type f) | while read -r f; do
  dst="/backups/uploads.age/$f.age"
  if [ ! -f "$dst" ]; then
    mkdir -p "$(dirname "$dst")"
    age -r "$BACKUP_RECIPIENT" -o "$dst.tmp" "/uploads/$f" && mv "$dst.tmp" "$dst"
  fi
done
missing=$(cd /uploads && find . -type f | while read -r f; do [ -f "/backups/uploads.age/$f.age" ] || echo "$f"; done | wc -l)
if [ "$missing" -ne 0 ]; then
  echo "backup FAILED: $missing uploaded files are not in the backup" >&2
  exit 1
fi

# Plain-text backups from before encryption are deleted once an encrypted one exists.
rm -f /backups/db/lifeos-*.dump
rm -rf /backups/uploads

# Retention: the 7 newest dumps, plus the newest 4 taken on a Sunday.
cd /backups/db
all=$(printf '%s\n' lifeos-*.dump.age | sort -r) # names are lifeos-YYYY-MM-DD.dump.age
keep=$( { echo "$all" | head -7
          for f in $all; do
            d=${f#lifeos-}; d=${d%.dump.age}
            [ "$(date -d "$d" +%u 2>/dev/null || echo 0)" = 7 ] && echo "$f"
          done | head -4; } | sort -u)
for f in lifeos-*.dump.age; do
  echo "$keep" | grep -qx "$f" || rm -f "$f"
done

date -Iseconds > /backups/last-success
# Backup status for monitoring (node-exporter's textfile collector reads backups/metrics).
mkdir -p /backups/metrics
printf '# HELP lifeos_backup_last_success_timestamp_seconds Time of the last good backup.\n# TYPE lifeos_backup_last_success_timestamp_seconds gauge\nlifeos_backup_last_success_timestamp_seconds %s\n' "$(date +%s)" > /backups/metrics/backup.prom.tmp
# World-readable on purpose: node-exporter runs as another user, and the file holds only a time.
chmod 755 /backups/metrics && chmod 644 /backups/metrics/backup.prom.tmp
mv /backups/metrics/backup.prom.tmp /backups/metrics/backup.prom
# Hand the files to the host user so backups can be copied off this machine.
chown -R "${HOST_UID:-1000}:${HOST_GID:-1000}" /backups
echo "backup ok: $out ($(du -h "$out" | cut -f1), encrypted); $(printf '%s\n' lifeos-*.dump.age | wc -l) dumps kept"
