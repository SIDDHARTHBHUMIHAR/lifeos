#!/bin/sh
# Nightly LifeOS backup (runs in the `backup` service). Writes to /backups:
#   db/lifeos-YYYY-MM-DD.dump   pg_dump custom format (compressed); 7 daily + 4 weekly (Sundays) kept
#   uploads/                    copy of uploaded files; files are never modified, so only new ones
#                               are copied and nothing is deleted here (survives accidental deletes)
#   last-success                timestamp checked by the service's healthcheck
set -eu
umask 077
mkdir -p /backups/db /backups/uploads
stamp=$(date +%Y-%m-%d)
tmp="/backups/db/.lifeos-$stamp.dump.tmp"
out="/backups/db/lifeos-$stamp.dump"

pg_dump -h postgres -U lifeos -d lifeos --format=custom --compress=6 --no-owner --file="$tmp"
pg_restore --list "$tmp" >/dev/null # refuse to keep a dump that doesn't read back
mv "$tmp" "$out"

# Copy files missing from the backup one by one. (BusyBox `cp -n` skips whole directories that
# already exist, so new files in them would never be backed up.)
(cd /uploads && find . -type f) | while read -r f; do
  if [ ! -f "/backups/uploads/$f" ]; then
    mkdir -p "/backups/uploads/$(dirname "$f")"
    cp -p "/uploads/$f" "/backups/uploads/$f"
  fi
done
missing=$(cd /uploads && find . -type f | while read -r f; do [ -f "/backups/uploads/$f" ] || echo "$f"; done | wc -l)
if [ "$missing" -ne 0 ]; then
  echo "backup FAILED: $missing uploaded files are not in the backup" >&2
  exit 1
fi

# Retention: the 7 newest dumps, plus the newest 4 taken on a Sunday.
cd /backups/db
all=$(printf '%s\n' lifeos-*.dump | sort -r) # names are lifeos-YYYY-MM-DD.dump
keep=$( { echo "$all" | head -7
          for f in $all; do
            d=${f#lifeos-}; d=${d%.dump}
            [ "$(date -d "$d" +%u 2>/dev/null || echo 0)" = 7 ] && echo "$f"
          done | head -4; } | sort -u)
for f in lifeos-*.dump; do
  echo "$keep" | grep -qx "$f" || rm -f "$f"
done

date -Iseconds > /backups/last-success
# Hand the files to the host user so backups can be read and copied off this machine.
chown -R "${HOST_UID:-1000}:${HOST_GID:-1000}" /backups
echo "backup ok: $out ($(du -h "$out" | cut -f1)); $(printf '%s\n' lifeos-*.dump | wc -l) dumps kept"
