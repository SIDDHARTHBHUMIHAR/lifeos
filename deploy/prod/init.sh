#!/usr/bin/env bash
# Writes deploy/prod/.env with freshly generated secrets. Never overwrites an existing file:
# losing ENCRYPTION_KEYS would make stored integration tokens unreadable.
set -euo pipefail
cd "$(dirname "$0")"
if [[ -f .env ]]; then
  echo "deploy/prod/.env already exists; not touching it." >&2
  exit 1
fi
rand() { openssl rand -base64 "$1" | tr -d '\n'; }
hex() { openssl rand -hex "$1"; }

# Reuse settings from the development .env when present (AI key, SMTP, GitHub App).
DEV=../../.env
fromdev() { [[ -f $DEV ]] && grep -E "^$1=" "$DEV" | head -1 | cut -d= -f2- || true; }

VAPID=$(cd ../../backend && go run ./cmd/vapidkeys)
HOST=$(tailscale status --json 2>/dev/null | sed -n 's/.*"DNSName": *"\([^"]*\)\.".*/\1/p' | head -1 || true)

umask 077
cat > .env <<ENV
# LifeOS production settings (generated $(date -u +%Y-%m-%d)). Keep this file private and backed up:
# ENCRYPTION_KEYS is needed to read stored integration tokens.
PUBLIC_URL=https://${HOST:-your-pc.your-tailnet.ts.net}

POSTGRES_PASSWORD=$(hex 24)
REDIS_PASSWORD=$(hex 24)
ENCRYPTION_KEYS=k1:$(rand 32)
GRAFANA_ADMIN_PASSWORD=$(hex 16)
${VAPID}
VAPID_SUBJECT=mailto:lifeos@example.com

AI_API_KEY=$(fromdev AI_API_KEY)
AI_MODEL=$(fromdev AI_MODEL)
AI_REASONING_EFFORT=low

# Optional: real email (e.g. Gmail with an app password: smtp.gmail.com, port 587).
SMTP_HOST=
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_FROM=

# Optional: GitHub App (docs/github-app.md); callback is PUBLIC_URL/api/v1/auth/github/callback.
GITHUB_APP_CLIENT_ID=$(fromdev GITHUB_APP_CLIENT_ID)
GITHUB_APP_CLIENT_SECRET=$(fromdev GITHUB_APP_CLIENT_SECRET)
GITHUB_APP_SLUG=$(fromdev GITHUB_APP_SLUG)
ENV
echo "Wrote deploy/prod/.env (PUBLIC_URL=https://${HOST:-your-pc.your-tailnet.ts.net})."
[[ -z $HOST ]] && echo "Tailscale isn't set up yet: edit PUBLIC_URL once it is." || true
