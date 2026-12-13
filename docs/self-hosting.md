# Self-hosting LifeOS

Run your own LifeOS on any Linux machine: a home server, an old laptop or a cloud VM. Everything
LifeOS needs is free and open source. The AI assistant can use Groq's free tier.

## Requirements

- Linux (x86-64) with **Docker** and **Docker Compose v2** (`docker compose version`), plus `curl`
  and `openssl`.
- About **2 GB of RAM** (around 4 GB with the optional monitoring) and **5 GB of disk**, plus your data.
- One of:
  - a **domain name** whose DNS points at the machine, with ports 80 and 443 reachable (for
    automatic HTTPS);
  - **Tailscale**, to use it from your own devices only;
  - nothing, to use it on this machine only (`http://localhost`).

## Install

1. Download the bundle of the latest release (`lifeos-vX.Y.Z.tar.gz` under Releases), then unpack it
   where it should live:
   ```
   tar -xzf lifeos-vX.Y.Z.tar.gz && cd lifeos
   ```
2. If the images are private, log in to the registry first:
   `docker login ghcr.io` (password: a GitHub token with `read:packages`).
3. Run the installer:
   ```
   ./lifeos install
   ```
   It asks how you'll open LifeOS (domain, Tailscale or this computer only), generates every
   password and key into `.env`, downloads the images, starts everything and waits until it's
   healthy.
4. Open the address it prints and create your account.
   - **Tailscale**: publish it with `sudo tailscale serve --bg 8088`. Enable MagicDNS and HTTPS
     certificates in the Tailscale admin console first.
   - **Domain**: the first visit can take a few seconds while Caddy gets the certificate.
5. On your phone, open the address and use **Add to Home Screen** / **Install app**. Then turn on
   push under Settings → Notifications.

Unattended installs work too:
`LIFEOS_YES=1 LIFEOS_MODE=3 LIFEOS_PORT=8088 ./lifeos install`
(`LIFEOS_MODE=1 LIFEOS_DOMAIN=lifeos.example.com` for a domain).

## Everyday use

| Task | Command |
| --- | --- |
| Status, version, last backup | `./lifeos status` |
| Logs | `./lifeos logs` · `./lifeos logs api` |
| Stop / start (data is kept) | `./lifeos stop` · `./lifeos start` |
| Apply `.env` changes | `./lifeos start` |
| Update to the newest release | `./lifeos update` (or `./lifeos update vX.Y.Z`) |
| Back up now | `./lifeos backup` |
| Restore | `./lifeos restore backups/db/lifeos-YYYY-MM-DD.dump.age` |
| Test that backups restore | `./lifeos restore-test` |

`update` takes a backup first, switches to the new version, runs the database migrations and
checks health. If the new version isn't healthy, it goes back to the previous one.

## Optional features (edit `.env`, then `./lifeos start`)

- **AI assistant**: `AI_API_KEY` from <https://console.groq.com> (free).
- **Email** (reminders, weekly report): any SMTP server, e.g. Gmail with an app password
  (`SMTP_HOST=smtp.gmail.com`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`).
- **GitHub**: create a GitHub App as described in `github-app.md`, with callback
  `PUBLIC_URL/api/v1/auth/github/callback`, and fill in the `GITHUB_APP_*` values.
- **Monitoring and alerts**: `docker compose --profile monitoring up -d` starts Prometheus,
  Alertmanager, node-exporter and Grafana (about 450 MB of RAM). Alerts (server down, errors, failed
  backups or restore tests, disk almost full, …) arrive as **System alerts** notifications for the
  owner (`OWNER_EMAILS`, or the first account): push, email and in-app. Grafana is at
  `PUBLIC_URL/grafana/`, user `admin`, password `GRAFANA_ADMIN_PASSWORD`. Errors are listed under
  Settings → System.

## Backups

They run nightly at 02:30 (the `TZ` in `.env`) into `./backups`: 7 daily plus 4 weekly database
dumps, and every uploaded file. All of it is **encrypted** (age) to a key generated at install.
Every Sunday a restore test proves the newest backup decrypts and restores. Check
`./lifeos status`, or run one now with `./lifeos restore-test`.

You lose at most a day of data (RPO 24 h), and a restore takes minutes (RTO 30 min).

**Copy `./backups` and `.env` to another machine or drive regularly, and keep them apart.**
`.env` holds `BACKUP_IDENTITY`, the only key that can decrypt the backups, and `ENCRYPTION_KEYS`,
which connected integrations need after a restore.

To move to a new machine, install LifeOS there, stop it, copy your old `.env` over the new one,
start it, then restore the latest dump.

## Security notes

- Only Caddy is exposed. The database, Redis and the internal metrics never leave Docker's
  network.
- Secrets are generated per install, and the API refuses to start in production with unsafe
  settings (a known development key, insecure cookies, or a non-HTTPS address other than
  localhost).
- Sign-up is open, so on a public domain anyone can create an account. Accounts are fully
  isolated from each other.
