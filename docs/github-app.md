# Setting up the LifeOS GitHub App

LifeOS reads GitHub through a **GitHub App** (see decision 9 in `PLAN.md`). One app serves both "Sign in with GitHub" and the GitHub data integration. Each environment (local, staging, production) needs its own app, because callback URLs differ.

## 1. Create the app

GitHub → **Settings → Developer settings → GitHub Apps → New GitHub App**.

| Field | Local development value |
|---|---|
| GitHub App name | `LifeOS Dev (<your-name>)` (must be globally unique) |
| Homepage URL | `http://localhost:3000` |
| Callback URL | `http://localhost:8000/api/v1/auth/github/callback` |
| Expire user authorization tokens | ✅ checked (LifeOS refreshes them) |
| Request user authorization (OAuth) during installation | ❌ **unchecked**. LifeOS starts every authorization itself so it can verify `state` |
| Enable Device Flow | ❌ |
| Setup URL (optional) | `http://localhost:3000/settings/integrations` with "Redirect on update" checked |
| Webhook → Active | ❌ unchecked. LifeOS polls on a schedule; webhooks need a public URL |

### Permissions (all **read-only**)

| Repository permission | Access | Used for |
|---|---|---|
| Metadata | Read (mandatory) | Repository list, stars, forks |
| Contents | Read | Commits |
| Pull requests | Read | Pull requests |
| Issues | Read | Issues |
| Actions | Read | Workflow runs / CI status |

| Account permission | Access | Used for |
|---|---|---|
| Email addresses | Read | Verified email when signing up with GitHub |

**Where can this GitHub App be installed?** Choose *Only on this account* for personal use, or *Any account* for a multi-user deployment.

## 2. Collect the credentials

On the app's page:

- **Client ID** (starts with `Iv`) → `GITHUB_APP_CLIENT_ID`
- **Generate a new client secret** → `GITHUB_APP_CLIENT_SECRET`
- The app's URL slug, `github.com/apps/<slug>` → `GITHUB_APP_SLUG`

Put them in `.env` (never commit them):

```bash
GITHUB_APP_CLIENT_ID=Iv23li...
GITHUB_APP_CLIENT_SECRET=...
GITHUB_APP_SLUG=lifeos-dev-yourname
```

Restart `make api` and `make worker`. Then `GET /api/v1/auth/providers` returns `{"github": true}` and the login page shows **Continue with GitHub**.

## 3. Install it on repositories

A GitHub App only sees repositories it is installed on. Install it from the app page (**Install App**), or use **Choose repositories** on LifeOS's Integrations page. LifeOS picks up newly added repositories on the next sync.

## How it behaves

- **Sign in with GitHub**: a new GitHub user gets a password-less LifeOS account using their verified primary email. If that email already belongs to a LifeOS account, sign-in is refused. That user should sign in with their password and use **Connect GitHub** in Settings. LifeOS never links accounts by email.
- **Tokens**: these are 8-hour access tokens with single-use refresh tokens, AES-GCM encrypted at rest. If the user revokes the app on GitHub, the integration shows **Reconnect**.
- **Disconnect**: revokes the app's authorization on GitHub and deletes all synced GitHub data from LifeOS. The GitHub sign-in link is kept.
- **Sync**: hourly (`SYNC_INTERVAL`). The first sync looks back 90 days. Activity is fetched for up to 50 most-recently-pushed repositories per run.
