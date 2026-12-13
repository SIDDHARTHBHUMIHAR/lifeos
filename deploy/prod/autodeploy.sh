#!/usr/bin/env bash
# Pull-based continuous deployment (decision 27). Run by cron every 5 minutes from the
# production checkout (~/lifeos-prod):
#   1. find the newest commit on main whose images CI published (images are only pushed when
#      every check passed),
#   2. check that commit out and pull those exact images,
#   3. restart the stack and wait for the health check,
#   4. roll back to the previous release if it isn't healthy.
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
flock -n 9 || exit 0 # a deploy is already running

token=$(cat "$here/.deploy-token")
registry=$(grep -E '^REGISTRY=' .env | cut -d= -f2- || true)
registry=${registry:-ghcr.io/siddharthbhumihar}
P=(docker compose --env-file .env -f compose.yml)

gitauth=(-c "http.extraHeader=Authorization: Basic $(printf 'x-access-token:%s' "$token" | base64 -w0)")
git -C "$root" "${gitauth[@]}" fetch -q origin main

# Newest commits first; deploy the first one CI published images for.
target=""
for sha in $(git -C "$root" rev-list --max-count=10 origin/main); do
  if docker manifest inspect "$registry/lifeos-api:sha-$sha" >/dev/null 2>&1 &&
     docker manifest inspect "$registry/lifeos-web:sha-$sha" >/dev/null 2>&1 &&
     docker manifest inspect "$registry/lifeos-backup:sha-$sha" >/dev/null 2>&1; then
    target=$sha
    break
  fi
done
[[ -n $target ]] || { log "no published images for recent main commits yet"; exit 0; }

current=$(cat .deployed 2>/dev/null || true)
[[ $target == "$current" ]] && exit 0
[[ $target == "$(cat .failed 2>/dev/null || true)" ]] && exit 0 # wait for a newer commit
log "deploying ${target:0:7} (was ${current:0:7})"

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
  local keep_a="sha-$1" keep_b="sha-${2:-none}" img tag
  for img in lifeos-api lifeos-web lifeos-backup; do
    for tag in $(docker images "$registry/$img" --format '{{.Tag}}'); do
      [[ $tag == "$keep_a" || $tag == "$keep_b" || $tag == local ]] && continue
      docker rmi "$registry/$img:$tag" >/dev/null 2>&1 || true
    done
  done
  docker image prune -f >/dev/null 2>&1 || true
}

if deploy "$target" && healthy; then
  echo "$target" > .deployed
  log "deployed ${target:0:7}"
  prune_images "$target" "$current"
  exit 0
fi

log "deploy of ${target:0:7} FAILED; rolling back to ${current:0:7}"
if [[ -n $current ]] && deploy "$current" && healthy; then
  log "rolled back to ${current:0:7}"
else
  log "ROLLBACK FAILED: check 'make prod-ps' and 'make prod-logs'"
fi
# Remember the failure so the same commit isn't retried every 5 minutes.
echo "$target" > .failed
exit 1
