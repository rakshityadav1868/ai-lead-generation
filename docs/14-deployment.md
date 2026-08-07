# Deployment

**Last updated: 2026-08-07**

## What you are deploying

Two separate Next.js apps in this repo:

| App | Path | What it is |
|---|---|---|
| **Scout** | repo root (`src/`) | The product: auth, onboarding, dashboard, **and the API**. Route handlers under `src/app/api/**` are the backend — there is no separate backend service to host. |
| **Landing** | `frontend/` | Marketing site. Independent, own `package.json`, deploy separately (or not at all). |

Scout is one deployable unit. Vercel works; so does any Node host (the repo has a
`Dockerfile` and `output: "standalone"` for that case).

## Origin resolution

Everything that needs this deployment's public URL — provider callbacks, canonical/OG
metadata, the API endpoints shown on the API-keys screen — resolves through
`src/lib/public-origin.ts`, in this order:

1. `APP_BASE_URL` → `NEXT_PUBLIC_APP_URL` → `NEXT_PUBLIC_SITE_URL`
2. Vercel's own `VERCEL_PROJECT_PRODUCTION_URL`, then `VERCEL_URL`
3. `http://localhost:3000` — **development only**

In production, a resolved localhost origin throws instead of being published. A dead
callback URL is worse than a failed boot.

Client components use `resolvePublicOriginForClient()`, which reads only `NEXT_PUBLIC_*`
as literal expressions — the bundler cannot inline anything else, and a server-only
variable compiles to `undefined` in the browser.

## Environment variables

### Required

| Variable | Notes |
|---|---|
| `FIREBASE_SERVICE_ACCOUNT_KEY` | Service-account JSON on one line. The only datastore. |
| `FIREBASE_PROJECT_ID` | Or inferred from the service account. |
| `OPENROUTER_API_KEY` | All model calls. |
| `UNIPILE_DSN`, `UNIPILE_API_KEY` | LinkedIn connectivity. |
| `CRON_SECRET` | Authenticates the automation tick. Without it the scheduler refuses to start. |

### Auth — pick one mode

- **Hosted (multi-tenant):** `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` + `CLERK_SECRET_KEY`.
- **Self-hosted (single workspace):** `RUN_LOCALLY=TRUE`, `LOCAL_APP_PASSWORD`,
  `LOCAL_SESSION_SECRET`.

`RUN_LOCALLY=TRUE` also grants unlimited entitlements and defaults automation to dry-run.
Setting `WHOP_API_KEY` withdraws the billing bypass (billing is then enforced); it does
**not** withdraw the dry-run default. Both states log a warning explaining themselves.

### Safety

`ENABLE_LIVE_AUTOMATION` (self-hosted) and `AUTOMATION_DRY_RUN` gate real sending. Leave
sending off until the LinkedIn account is warmed up.

## Scheduling the automation tick

The tick drives discovery, follow-ups and reply handling. Two mechanisms:

- **Long-running host** (Docker, VPS): `src/instrumentation.ts` runs it in-process every
  2 minutes. Nothing to configure.
- **Vercel:** serverless processes freeze between requests, so the in-process timer is
  skipped there (detected via `process.env.VERCEL`). `vercel.json` declares a cron every
  5 minutes instead. Vercel sends `Authorization: Bearer $CRON_SECRET`, which the route
  already accepts — so just set `CRON_SECRET` in project settings.

Cron frequency on Vercel Hobby is limited to once per day; automation needs Pro.

A Firestore lock keeps a single tick running at a time, so an extra external cron is safe.

## Firestore indexes

Deploy them, once, or campaign enrollments are selected by an unordered scan and can be
starved:

```bash
firebase deploy --only firestore:indexes
```

`firestore.rules` denies all direct client access on purpose — the app reaches Firestore
only through the Admin SDK, which bypasses rules. Do not loosen it.

## Values you can only set after the first deploy

These depend on the URL the platform assigns, so deploy once, then set them and redeploy.

| Value | Where | Why it cannot be known earlier |
|---|---|---|
| `APP_BASE_URL` / `NEXT_PUBLIC_SITE_URL` | Scout env | Your final domain. On Vercel the app falls back to the deployment URL, so the first deploy works — but set this to a stable custom domain before connecting LinkedIn, or callbacks point at a URL that changes. |
| `NEXT_PUBLIC_DASHBOARD_URL` | Landing site env | The landing site's CTAs need Scout's deployed URL. Until set, "Get started" points at `localhost:3001`. |
| Unipile webhooks | Unipile dashboard / auto-registered | Registered against `APP_BASE_URL`; they must be re-registered if the domain changes. |
| Clerk allowed origins / redirect URLs | Clerk dashboard | Clerk rejects sign-in from an origin it does not know. |
| Whop redirect + webhook URLs | Whop dashboard | Only if billing is enabled. |

## Known constraints

- `maxDuration = 300` on `/api/jobs/automation-tick` and `/api/jobs/llm-diagnostics`.
  Vercel Hobby caps function duration well below this; Pro is required.
- LinkedIn connection cannot work from `localhost` in any configuration: Unipile delivers
  the result server-to-server and cannot reach a loopback address. Use the deployed URL,
  or a tunnel for local testing.
- `output: "standalone"` is set for Docker. Vercel ignores it; harmless to leave.
