#!/usr/bin/env bash
# Continuous delivery with a staging check and an approval step (decisions 27, 31). Run by
# cron every 5 minutes from the production checkout (~/lifeos-prod):
#
#   STAGING (automatic): the newest commit on main whose images CI published (images are only
#   pushed when every check passed) is started as a throwaway "lifeos-staging" stack on a copy
#   of the latest production backup, so migrations run against real data. It runs without the
#   worker and without production's keys, so it can't sync integrations or notify anyone.
#   Smoke tests run, then it's removed. The result is kept in .staging/<sha>.
#
#   PRODUCTION (approved): only a release tag (vX.Y.Z, created with `make release`) whose
#   commit passed staging is deployed, using exactly the images staging tested. Health check,
#   automatic rollback on failure.
#
# Needs deploy/prod/.deploy-token (fine-grained token: this repo, Contents + Actions read-only)
# and a one-time `docker login ghcr.io` with a read:packages token.
set -euo pipefail

# Git may rewrite this file mid-run (checkout below); run from a private copy.
if [[ -z ${LIFEOS_AUTODEPLOY_COPY:-} ]]; then
  copy=$(mktemp)
  cp "$0" "$copy"
  LIFEOS_AUTODEPLOY_COPY=$copy exec bash "$copy" "$(cd "$(dirname "$0")" && pwd)" "$@"
fi
trap 'rm -f "$LIFEOS_AUTODEPLOY_COPY"' EXIT
here=$1 # deploy/prod of the production checkout
cd "$here"
root=$(cd ../.. && pwd)

log() { echo "$(date -Iseconds) $*"; }
exec 9>"$here/.autodeploy.lock"
flock -n 9 || exit 0 # a run is already in progress

token=$(cat "$here/.deploy-token")
registry=$(grep -E '^REGISTRY=' .env | cut -d= -f2- || true)
registry=${registry:-ghcr.io/siddharthbhumihar}
P=(docker compose --env-file .env -f compose.yml)
mkdir -p .staging

gitauth=(-c "http.extraHeader=Authorization: Basic $(printf 'x-access-token:%s' "$token" | base64 -w0)")
git -C "$root" "${gitauth[@]}" fetch -q --tags origin main

published() { # sha: CI published all images for it
  local c
  for c in api web backup; do
    docker manifest inspect "$registry/lifeos-$c:sha-$1" >/dev/null 2>&1 || return 1
  done
}

# Status for monitoring (node-exporter textfile): the newest staging result.
metrics() { # ok(0/1) sha
  mkdir -p backups/metrics
  {
    echo "# HELP lifeos_staging_ok Whether the newest staged commit passed its checks."
    echo "# TYPE lifeos_staging_ok gauge"
    echo "lifeos_staging_ok{commit=\"${2:0:7}\"} $1"
  } > backups/metrics/staging.prom.tmp
  chmod 755 backups/metrics
  chmod 644 backups/metrics/staging.prom.tmp
  mv backups/metrics/staging.prom.tmp backups/metrics/staging.prom
}

# --- staging ---------------------------------------------------------------------------------

staging_dir=""
staging_down() {
  if [[ -n $staging_dir ]]; then
    docker compose -p lifeos-staging --project-directory "$staging_dir" --env-file "$staging_dir/.env" \
      -f "$staging_dir/compose.yml" down -v >/dev/null 2>&1 || true
    rm -rf "$staging_dir"
    staging_dir=""
  fi
}
trap 'staging_down; rm -f "$LIFEOS_AUTODEPLOY_COPY"' EXIT

smoke_failure=""
smoke() { # base_url origin: the key journeys work against the restored data
  local base=$1 origin=$2 jar code path
  jar=$(mktemp)
  check() { [[ $1 == "$2" ]] || { smoke_failure="$3 (got $1, want $2)"; return 1; }; }
  code=$(curl -s -o /dev/null -w '%{http_code}' "$base/login"); check "$code" 200 "login page" || return 1
  code=$(curl -s -o /dev/null -w '%{http_code}' "$base/manifest.webmanifest"); check "$code" 200 "manifest" || return 1
  # The Origin must be the stack's own address (PUBLIC_URL): the API refuses other origins.
  local h=(-H "Origin: $origin" -H 'Content-Type: application/json' -b "$jar" -c "$jar")
  code=$(curl -s -o /dev/null -w '%{http_code}' "${h[@]}" -X POST "$base/api/v1/auth/register" \
    -d '{"email":"staging-smoke@example.invalid","password":"staging-smoke-password","display_name":"Smoke"}')
  check "$code" 201 "register" || return 1
  code=$(curl -s -o /dev/null -w '%{http_code}' "${h[@]}" -X POST "$base/api/v1/tasks" -d '{"title":"smoke"}')
  check "$code" 201 "create task" || return 1
  for path in "/api/v1/tasks" "/api/v1/calendar?from=2026-01-01&to=2026-01-31" "/api/v1/finance/transactions" \
              "/api/v1/knowledge/notes" "/api/v1/insights" "/api/v1/users/me/export"; do
    code=$(curl -s -o /dev/null -w '%{http_code}' "${h[@]}" "$base$path"); check "$code" 200 "GET $path" || return 1
  done
  code=$(curl -s -o /dev/null -w '%{http_code}' "${h[@]}" -X DELETE "$base/api/v1/users/me" -d '{"password":"staging-smoke-password"}')
  check "$code" 204 "delete account" || return 1
  rm -f "$jar"
}

stage() { # sha -> 0 passed, 1 failed, 2 postponed
  local sha=$1 port=8090 avail
  avail=$(awk '/MemAvailable/ {print int($2/1024)}' /proc/meminfo)
  if (( avail < 700 )); then
    log "staging ${sha:0:7} postponed: only ${avail} MB of memory available"
    return 2
  fi
  staging_dir=$(mktemp -d)
  git -C "$root" archive "$sha" deploy/prod | tar -x -C "$staging_dir" --strip-components=2
  local keys
  keys=$(docker run --rm --entrypoint age-keygen "$registry/lifeos-backup:sha-$sha" 2>&1)
  # Fresh secrets: production's encryption key is NOT given, so stored integration tokens can't
  # be decrypted; no push/email/AI keys, so staging can't reach anyone.
  cat > "$staging_dir/.env" <<ENV
LIFEOS_PROJECT=lifeos-staging
REGISTRY=$registry
IMAGE_TAG=sha-$sha
PUBLIC_URL=http://localhost:$port
LIFEOS_HTTP_BIND=127.0.0.1:$port
POSTGRES_PASSWORD=$(openssl rand -hex 16)
REDIS_PASSWORD=$(openssl rand -hex 16)
ENCRYPTION_KEYS=k1:$(openssl rand -base64 32)
GRAFANA_ADMIN_PASSWORD=$(openssl rand -hex 16)
BACKUP_RECIPIENT=$(sed -n 's/.*public key: //p' <<<"$keys")
BACKUP_IDENTITY=$(grep '^AGE-SECRET-KEY-' <<<"$keys")
ENV
  mkdir -p "$staging_dir/backups/db"
  local S=(docker compose -p lifeos-staging --project-directory "$staging_dir" --env-file "$staging_dir/.env" -f "$staging_dir/compose.yml")
  local fail="" dump ok=""

  "${S[@]}" pull -q migrate api web >/dev/null 2>&1 || fail="pulling images failed"
  [[ -z $fail ]] && { "${S[@]}" up -d postgres redis >/dev/null 2>&1 || fail="database didn't start"; }
  # Production's newest backup, decrypted with production's identity and restored into staging.
  dump=$(find backups/db -name 'lifeos-*.dump.age' 2>/dev/null | sort | tail -1)
  if [[ -z $fail && -n $dump ]]; then
    for _ in $(seq 1 30); do "${S[@]}" exec -T postgres pg_isready -U lifeos -d lifeos >/dev/null 2>&1 && break; sleep 2; done
    local prod_identity
    prod_identity=$(grep -E '^BACKUP_IDENTITY=' .env | cut -d= -f2-)
    # shellcheck disable=SC2016 # the script runs (and expands) inside the container
    if ! docker run --rm -e ID="$prod_identity" -v "$here/backups/db:/db:ro" --entrypoint sh "$registry/lifeos-backup:sha-$sha" \
          -c 'printf "%s\n" "$ID" > /tmp/id && age -d -i /tmp/id "/db/$1"' sh "$(basename "$dump")" |
        "${S[@]}" exec -T postgres pg_restore -U lifeos -d lifeos --no-owner --single-transaction >/dev/null 2>&1; then
      fail="restoring the production backup failed"
    fi
  fi
  # Everything except the worker: it would run jobs (syncs, reminders) on a copy of real data.
  [[ -z $fail ]] && { "${S[@]}" up -d --no-build migrate api web caddy >/dev/null 2>&1 || fail="stack didn't start (migrations?)"; }
  if [[ -z $fail ]]; then
    for _ in $(seq 1 60); do curl -sf -m 5 "http://127.0.0.1:$port/api/v1/health/ready" >/dev/null && ok=1 && break; sleep 3; done
    [[ -n $ok ]] || fail="API never became healthy"
  fi
  if [[ -z $fail ]]; then
    smoke "http://127.0.0.1:$port" "http://localhost:$port" || fail="smoke test failed: $smoke_failure"
  fi
  if [[ -n $fail ]]; then
    "${S[@]}" logs --no-log-prefix --tail=15 migrate api 2>/dev/null | sed 's/^/    /' || true
  fi
  staging_down
  if [[ -z $fail ]]; then
    echo "ok $(date -Iseconds)" > ".staging/$sha"
    metrics 1 "$sha"
    log "staging ${sha:0:7}: passed (migrations on a copy of production data, smoke tests)"
    return 0
  fi
  echo "failed $(date -Iseconds) $fail" > ".staging/$sha"
  metrics 0 "$sha"
  log "staging ${sha:0:7}: FAILED ($fail)"
  return 1
}

newest_main=""
for sha in $(git -C "$root" rev-list --max-count=10 origin/main); do
  if published "$sha"; then newest_main=$sha; break; fi
done
if [[ -n $newest_main && ! -f .staging/$newest_main ]]; then
  log "staging ${newest_main:0:7}…"
  stage "$newest_main" || true
fi
find .staging -type f -mtime +30 -delete 2>/dev/null || true

# --- production --------------------------------------------------------------------------------

# The newest release tag (vX.Y.Z, highest version first) is the approved one.
tag=$(git -C "$root" tag -l 'v*' --sort=-version:refname | head -1)
[[ -n $tag ]] || exit 0
target=$(git -C "$root" rev-list -n 1 "$tag")
current=$(cat .deployed 2>/dev/null || true)
[[ $target == "$current" ]] && exit 0
[[ $target == "$(cat .failed 2>/dev/null || true)" ]] && exit 0 # wait for a newer release
# Never move production backwards: a release older than what's running is not an upgrade.
if [[ -n $current ]] && git -C "$root" merge-base --is-ancestor "$target" "$current" 2>/dev/null; then
  exit 0
fi
if ! published "$target"; then
  log "release $tag: images not published yet"
  exit 0
fi
if [[ ! -f .staging/$target ]]; then
  log "release $tag: staging it first"
  stage "$target" || true
fi
if ! grep -q '^ok' ".staging/$target" 2>/dev/null; then
  log "release $tag (${target:0:7}) not deployed: staging didn't pass ($(cat ".staging/$target" 2>/dev/null || echo 'not staged yet'))"
  exit 0
fi
log "deploying release $tag (${target:0:7}, was ${current:0:7})"

deploy() { # sha
  git -C "$root" checkout -q --detach "$1"
  if grep -qE '^IMAGE_TAG=' .env; then
    sed -i -E "s/^IMAGE_TAG=.*/IMAGE_TAG=sha-$1/" .env
  else
    echo "IMAGE_TAG=sha-$1" >> .env
  fi
  "${P[@]}" pull -q migrate api worker web backup
  "${P[@]}" up -d --no-build --remove-orphans
  "${P[@]}" restart caddy >/dev/null # pick up Caddyfile changes
}

healthy() {
  for _ in $(seq 1 60); do
    if curl -sf -m 5 http://127.0.0.1:8088/api/v1/health/ready >/dev/null &&
       curl -sf -m 5 -o /dev/null http://127.0.0.1:8088/login; then
      return 0
    fi
    sleep 3
  done
  return 1
}

# Keep only the images of the running and the previous release (needed for rollback); the disk
# on this machine is small and every deploy pulls new images.
prune_images() {
  local keep_a="sha-$1" keep_b="sha-${2:-none}" img t
  for img in lifeos-api lifeos-web lifeos-backup; do
    for t in $(docker images "$registry/$img" --format '{{.Tag}}'); do
      [[ $t == "$keep_a" || $t == "$keep_b" || $t == local ]] && continue
      docker rmi "$registry/$img:$t" >/dev/null 2>&1 || true
    done
  done
  docker image prune -f >/dev/null 2>&1 || true
}

if deploy "$target" && healthy; then
  echo "$target" > .deployed
  echo "$tag" > .deployed-version
  log "deployed release $tag (${target:0:7})"
  prune_images "$target" "$current"
  exit 0
fi

log "deploy of $tag FAILED; rolling back to ${current:0:7}"
if [[ -n $current ]] && deploy "$current" && healthy; then
  log "rolled back to ${current:0:7}"
else
  log "ROLLBACK FAILED: check 'make prod-ps' and 'make prod-logs'"
fi
# Remember the failure so the same release isn't retried every 5 minutes.
echo "$target" > .failed
exit 1
