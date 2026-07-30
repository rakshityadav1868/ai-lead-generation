# Scout — AI outbound for B2B

Scout is an AI sales workspace for finding qualified LinkedIn prospects, drafting
contextual outreach, running human-paced campaigns, and handling replies. It runs
as a single Next.js application: the app understands your business, builds an ICP,
finds warm people via **Unipile**, and runs LinkedIn outreach (invites + first
messages). Discovery never touches raw LinkedIn cookies or a browser — Unipile
owns the entire LinkedIn network layer.

---

## Stack

| Layer | Tech |
|--------|------|
| App | Next.js 16 (App Router) + React 19, TypeScript |
| Runtime / package manager | Bun 1.3 |
| Data | Firebase Firestore, via the server-side Firebase Admin SDK only |
| Auth | Clerk (hosted mode) or a signed local session cookie (`RUN_LOCALLY=TRUE`) |
| People data | **Unipile** LinkedIn API (`UNIPILE_DSN`, `UNIPILE_API_KEY`) |
| LLM | DeepSeek V4 Flash via OpenRouter (`OPENROUTER_API_KEY`) |
| Billing | Whop (hosted mode only, dormant without keys) |
| Email | Resend (optional, transactional only) |
| Analytics | PostHog (optional) |
| Deploy | Docker / Docker Compose |
| Landing page | separate Next.js app in `frontend/` (unchanged) |

The legacy Go + Postgres + Supabase backend that previously lived in `cmd/` and
`internal/` has been removed. Existing Postgres data is not migrated; Firestore
starts fresh.

---

## Layout

```
/src/lib/**            server + shared libraries (Firestore, Unipile, the LLM
                       client, automation, billing, auth, email)
/src/app/api/**        route handlers, including the agent API and MCP endpoint
/src/app/(app)/**      the dashboard
/src/proxy.ts          request middleware (auth gate, origin checks)
/firestore.rules       denies all direct client access; the Admin SDK bypasses it
/frontend/**           the marketing landing page, its own separate Next.js app
```

---

## Local run

Install Bun 1.3 (or Docker with Compose), then:

```bash
cp .env.example .env    # fill in every uncommented blank value
bun install
bun run dev             # http://localhost:3000
```

Production-style local server:

```bash
bun install
bun run build
bun start
```

With Docker:

```bash
docker compose up --build -d
docker compose logs -f scout
```

Compose publishes the app on `127.0.0.1:3000` only. Put an HTTPS reverse proxy
in front of it before exposing it on a LAN or the public internet, and set
`APP_BASE_URL` to the exact public origin.

Health check: `GET http://localhost:3000/api/health`.

Bun is the package manager and script runner, but `bun run dev` deliberately
starts Next on Node rather than under `bun --bun`: in dev, Turbopack loads
`serverExternalPackages` (firebase-admin among them) through a hashed specifier
that only resolves via a loader hook Next installs in Node. Production is
unaffected — `build` and `start` run under Bun.

---

## Provider setup

1. **Firebase** — create a dedicated project, enable Firestore, create a service
   account. Deploy `firebase deploy --only firestore:indexes,firestore:rules`.
2. **Unipile** — create an account and obtain its DSN, API key, and webhook secret.
3. **OpenRouter** — create an API key at https://openrouter.ai/keys. Every model
   call in the app runs through it, defaulting to DeepSeek V4 Flash.
4. **Clerk / Whop / Resend / PostHog** — hosted-mode extras. They stay dormant
   behind their env flags until keys are supplied.

`docs/migration-server.md` documents every environment variable, the Firestore
collections and indexes, and the full provider checklist.

---

## Safety defaults

- Automation is dry-run unless `ENABLE_LIVE_AUTOMATION=true`.
- `AUTOMATION_DISABLED=true` prevents scheduler startup and manual tick execution.
- Invite spacing, daily quotas, retry ceilings, and per-tick send budgets are
  always enforced.
- Job routes (`/api/jobs/*`) require `CRON_SECRET` with constant-time comparison.
- Website fetching blocks private/reserved IPs (SSRF: DNS pinning, redirect
  re-validation, no credentialed URLs).
- Never commit `.env`, service-account JSON, or LinkedIn cookies.

---

## Development

```bash
bun install
bunx tsc --noEmit
bun run build
```

Runtime configuration is validated when the server starts, so builds do not need
secrets.

---

## Docs map

| Doc | Topic |
|-----|--------|
| [docs/migration-server.md](docs/migration-server.md) | Env vars, Firestore model, provider setup |
| [docs/migration-ui.md](docs/migration-ui.md) | Dashboard UI migration notes |
| [docs/01-product.md](docs/01-product.md) | Product definition |
| [docs/02-workflow.md](docs/02-workflow.md) | User + system workflow |
| [docs/10-roadmap.md](docs/10-roadmap.md) | Roadmap |

Docs under `docs/0*`–`docs/13*` predate this migration and describe the retired
Go/Postgres architecture; treat them as historical.

---

## License

MIT — see [LICENSE](LICENSE). Portions of this application are derived from an
MIT-licensed upstream project; its copyright notice is retained in `LICENSE`.
