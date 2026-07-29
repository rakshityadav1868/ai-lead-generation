# Server migration notes

The Go + Postgres + Supabase backend was deleted and replaced by a Next.js 16 +
React 19 application backed by Firestore. This document covers the server half:
environment variables, the Firestore data model and required indexes, and the
provider accounts an operator has to create before the app will start.

There is **no data migration**. Firestore starts empty; the old Postgres
database is left behind.

---

## 1. Runtime modes

One codebase serves two modes, selected by `RUN_LOCALLY`.

| | Self-hosted (`RUN_LOCALLY=TRUE`) | Hosted (unset) |
|---|---|---|
| Auth | signed HTTP-only session cookie (`scout_local_session`), single workspace | Clerk, one workspace per user |
| Billing | none, plan caps removed | Whop subscription required |
| Marketing / hosted mail | off; non-app routes return 404 | on |
| Transactional mail | operator's own Resend account (optional) | Resend |

`src/proxy.ts` implements the gate for both modes. `src/lib/server/runtime-config.ts`
validates configuration at server start, so a misconfigured instance fails loudly
rather than serving an unprotected app.

Self-hosted access control:

- `LOCAL_APP_PASSWORD` is required (minimum 12 characters) unless
  `LOCAL_ALLOW_OPEN_ACCESS=true` is set explicitly. A blank password with no
  opt-in fails startup.
- `LOCAL_SESSION_SECRET` is always required, minimum 32 characters. Changing it
  invalidates every existing session.
- `POST /api/local-auth/login` only accepts requests whose `Origin` matches
  `APP_BASE_URL`, throttles wrong passwords per source IP, and sanitizes the
  `?next=` return path to same-origin relative paths.

---

## 2. Environment variables

Every variable the application reads. `.env.example` is the authoritative
template; this table explains what each one does.

### Required in both modes

| Variable | Secret | Behavior |
|---|---:|---|
| `APP_BASE_URL` | no | Canonical origin, no trailing slash. HTTPS required off localhost. Used for callbacks, email links, and the login origin check. |
| `FIREBASE_PROJECT_ID` | no | Dedicated Firebase project. |
| `FIREBASE_SERVICE_ACCOUNT_KEY` | yes | Service-account JSON. Malformed JSON fails startup. |
| `UNIPILE_DSN` | no | Unipile endpoint. |
| `UNIPILE_API_KEY` | yes | Unipile credential. |
| `UNIPILE_WEBHOOK_SECRET` | yes | Authenticates reply and relation webhooks (header `x-scout-webhook-secret`). |

### Self-hosted mode

| Variable | Secret | Behavior |
|---|---:|---|
| `RUN_LOCALLY` | no | `TRUE` selects built-in single-workspace authentication. |
| `LOCAL_APP_PASSWORD` | yes | Access password. Minimum 12 characters when set. |
| `LOCAL_ALLOW_OPEN_ACCESS` | no | Exactly `true` allows a passwordless welcome screen. |
| `LOCAL_SESSION_SECRET` | yes | HMAC key for session tokens. Minimum 32 characters. |
| `LOCAL_USER_NAME`, `LOCAL_USER_EMAIL` | no | Display identity for the single local workspace. |

### Gemini / Vertex

| Variable | Secret | Behavior |
|---|---:|---|
| `GEMINI_API_KEY` | yes | Gemini Developer API path. |
| `GEMINI_MODEL` | no | Default model. Ships as `gemini-3.6-flash`. |
| `GEMINI_SEARCH_MODEL` | no | Model for search-grounded calls (website analysis fallback, onboarding lead preview). Defaults to `gemini-3.6-flash` independently of `GEMINI_MODEL`, because older flash models time out on grounded calls. |
| `GOOGLE_CLOUD_PROJECT` | no | Vertex project (alternative to `GEMINI_API_KEY`). |
| `GOOGLE_CLOUD_LOCATION` | no | Vertex location, e.g. `global`. |
| `GOOGLE_APPLICATION_CREDENTIALS_JSON` | yes | Vertex service-account JSON. |
| `GEMINI_GOOGLE_CLOUD_PROJECT` | no | Override for the Vertex project the Gemini client resolves. |
| `VERTEX_AI_LOCATION` | no | Override for the Vertex location. |

### Automation

| Variable | Secret | Behavior |
|---|---:|---|
| `CRON_SECRET` | yes | Required unless automation is disabled. Checked on `/api/jobs/*` with constant-time comparison (header `x-cron-secret` or `Authorization: Bearer`). |
| `AUTOMATION_JOB_SECRET` | yes | Alternative job-route secret, accepted alongside `CRON_SECRET`. |
| `ENABLE_LIVE_AUTOMATION` | no | Live sends stay off unless exactly `true`. |
| `AUTOMATION_DISABLED` | no | Emergency stop. Skips scheduler startup and job execution, and permits omitting `CRON_SECRET`. |
| `AUTOMATION_DRY_RUN` | no | Forces dry-run decisions. |
| `AUTOMATION_PAUSED` | no | Pauses scheduling globally. |
| `AUTOMATION_PAUSED_WORKSPACE_IDS` | no | Comma-separated workspaces to pause. |

### Hosted-only, dormant until keys are supplied

| Variable | Secret | Behavior |
|---|---:|---|
| `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` | no | Clerk frontend key. Required in hosted mode. |
| `CLERK_SECRET_KEY` | yes | Clerk backend key. Required in hosted mode. |
| `CLERK_WEBHOOK_SIGNING_SECRET` | yes | Verifies `/api/webhooks/clerk` (read by `@clerk/nextjs/webhooks`). |
| `WHOP_API_KEY` | yes | Whop billing API. |
| `WHOP_COMPANY_ID` | no | Whop company scope. |
| `WHOP_PLAN_ID`, `WHOP_SOLO_PLAN_ID`, `WHOP_STARTUP_PLAN_ID` | no | Checkout plan ids. |
| `WHOP_WEBHOOK_SECRET` | yes | Verifies `/api/webhooks/whop`. |
| `RESEND_API_KEY` | yes | Transactional mail. Without it, sends are skipped and outreach still works. |
| `RESEND_FROM_EMAIL` | mixed | Sender address, and the fallback for every hosted identity address below. |
| `HOSTED_SUPPORT_EMAIL`, `HOSTED_CONTACT_EMAIL`, `HOSTED_CONTACT_FORM_FROM`, `HOSTED_CONTACT_FORM_TO`, `HOSTED_NEW_SIGNUP_FROM`, `HOSTED_NEW_SIGNUP_TO`, `HOSTED_WELCOME_FROM` | mixed | Hosted mail identity, all defaulting to `RESEND_FROM_EMAIL`. See `src/lib/brand-identity.ts`. |
| `HOSTED_GITHUB_REPO` | no | Public source repository shown in app copy, as `owner/name`. |
| `NEXT_PUBLIC_POSTHOG_KEY`, `NEXT_PUBLIC_POSTHOG_HOST` | no | Product analytics. Off when unset. |

### URLs and misc

| Variable | Behavior |
|---|---|
| `NEXT_PUBLIC_SITE_URL`, `NEXT_PUBLIC_APP_URL` | Public origin for metadata and agent-facing docs. Fall back to `APP_BASE_URL`, then `http://localhost:3000`. |
| `MCP_ALLOWED_ORIGINS` | Comma-separated extra browser origins allowed to call `/api/agent/v1/mcp`. |
| `ALLOWED_DEV_ORIGINS` | Dev only. Extra hostnames for Next HMR behind a tunnel or proxy. Comma-separated, hostname only. |
| `PORT`, `NODE_ENV` | Standard Next/Node. |

---

## 3. Firestore data model

Every collection is top level and keyed by `workspaceId` on the document, not
nested under a workspace document. All access goes through the Admin SDK on the
server; `firestore.rules` denies every direct client read and write.

| Collection | Contents |
|---|---|
| `workspaces` | One document per workspace: settings, onboarding state, billing, time zone. |
| `productProfiles` | The product / ICP profile a workspace's discovery and copy are built from. |
| `agents` | Lead finders: prompt, filters, signal sources, schedule, send window, status. |
| `groups` | Lead groups an agent writes into. |
| `leads` | Discovered and scored people, with their qualification record. |
| `leadSignals` | Raw discovery signals before promotion to a lead. |
| `campaigns` | Outreach sequences (connection request, waits, messages). |
| `campaignEnrollments` | One lead's position in one campaign, with `nextActionAt` driving the scheduler. |
| `conversations` | LinkedIn reply threads captured from Unipile webhooks. |
| `linkedinAccounts` | Connected Unipile accounts per workspace. |
| `agentApiKeys` | Agent API / MCP tokens, hashed at rest, prefix `scout_agent_`. |
| `automationRuns` | Per-tick automation decisions, including dry-run output. |
| `automationLocks` | Tick locks so only one process advances work at a time. |
| `actionSpacing` | Per-account send-slot spacing state. |
| `usageDays` | Per-local-day invite and message counters. |
| `notificationLocks` | Deduplication for operational notification email. |
| `rateLimits` | Expiring shared request ceilings across app processes. TTL on `expiresAt`. |
| `mailingList` | Signup mailing list entries and unsubscribe tokens. |
| `surveyResponses` | Submissions from `/surveys/[slug]`. |

`rateLimits`, `automationLocks`, `actionSpacing`, `notificationLocks` and
`usageDays` are operational, not CRM data. They rebuild naturally after a
restore.

### Required composite indexes

`firestore.indexes.json` is the source of truth. Deploy it with
`firebase deploy --only firestore:indexes`.

- `campaignEnrollments`: `workspaceId` ASC, `status` ASC, `nextActionAt` ASC
- `campaignEnrollments`: `workspaceId` ASC, `nextActionAt` ASC
- `campaignEnrollments`: `campaignId` ASC, `workspaceId` ASC, `nextActionAt` ASC

Field override: `rateLimits.expiresAt` carries a TTL policy, so expired
rate-limit documents are removed by Firestore rather than by the app.

Any index Firestore asks for at runtime that is not listed above should be added
to `firestore.indexes.json` rather than created only in the console.

---

## 4. Provider setup checklist

1. **Firebase** — create a dedicated project (never reuse another environment's).
   Enable Firestore, create a service account, and put its JSON in
   `FIREBASE_SERVICE_ACCOUNT_KEY`. Deploy both
   `firebase deploy --only firestore:indexes` and
   `firebase deploy --only firestore:rules`. The shipped rules deny all direct
   client access; keep them deployed so a leaked project id or web API key
   cannot read your data.

2. **Unipile** — create an account and obtain its DSN, API key, and webhook
   secret. Unipile is paid, and LinkedIn can restrict automated accounts.
   Connect and reply callbacks need a reachable HTTPS `APP_BASE_URL`.

   - LinkedIn connect registers a server-to-server notify URL at
     `{APP_BASE_URL}/api/connect/callback`. That endpoint requires a
     high-entropy, one-time connect token issued when the flow starts and
     consumed on success, and verifies the returned account exists in the
     configured Unipile account. Shared secrets are never placed in callback
     URLs.
   - Reply and relation webhooks use `/api/webhooks/unipile` with the header
     `x-scout-webhook-secret` carrying `UNIPILE_WEBHOOK_SECRET`.

3. **Gemini or Vertex** — either create a Gemini API key
   (`GEMINI_API_KEY`), or configure Vertex with `GOOGLE_CLOUD_PROJECT`,
   `GOOGLE_CLOUD_LOCATION` and `GOOGLE_APPLICATION_CREDENTIALS_JSON`, enable
   Vertex AI, and grant the service account the Vertex AI User role.

4. **Clerk** (hosted mode only) — create an application, set
   `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` and `CLERK_SECRET_KEY`. Add a webhook to
   `/api/webhooks/clerk` for `user.created` and `session.created`, and set its
   signing secret. Self-hosted mode returns 404 on this route.

5. **Whop** (hosted mode only, dormant) — create the company and plans, set
   `WHOP_API_KEY`, `WHOP_COMPANY_ID`, the plan ids, and a webhook to
   `/api/webhooks/whop` with `WHOP_WEBHOOK_SECRET`.

6. **Resend** (optional) — create an API key and a verified sender. Without it,
   notification sends are skipped; outreach is unaffected.

7. **PostHog** (optional) — set `NEXT_PUBLIC_POSTHOG_KEY` and
   `NEXT_PUBLIC_POSTHOG_HOST`.

8. **Scheduler** — the process can run a built-in scheduler that calls
   `GET /api/jobs/automation-tick` with `CRON_SECRET`. Keep
   `ENABLE_LIVE_AUTOMATION=false` and review dry-run decisions in
   `automationRuns` before enabling live sends. Never put `CRON_SECRET` in
   browser-facing URLs or public logs.

---

## 5. Route surface

| Route | Purpose |
|---|---|
| `/api/health` | Liveness, used by the Docker healthcheck. |
| `/api/local-auth/login`, `/logout` | Self-hosted session. |
| `/api/webhooks/clerk`, `/unipile`, `/whop` | Provider webhooks, each with its own shared secret or signature check. |
| `/api/connect/linkedin`, `/api/connect/callback` | Unipile hosted-auth connect flow with a consume-once token. |
| `/api/jobs/automation-tick`, `/gemini-diagnostics`, `/mailing-list-backfill` | Secret-gated job routes. |
| `/api/billing/plan`, `/api/billing/status` | Subscription state for the UI. |
| `/api/website-analysis`, `/api/website-preview` | Signed-in only, rate limited, SSRF-guarded website fetching. |
| `/api/onboarding/lead-preview` | Signed-in only, rate limited, bounded body. |
| `/api/surveys/submit` | Rate-limited survey submission. |
| `/api/mailing-list/unsubscribe` | One-click unsubscribe landing page. |
| `/api/app/sidebar-data` | Dashboard sidebar payload. |
| `/api/agent/v1/*` | Agent REST API, MCP endpoint, and OpenAPI schema. Bearer `scout_agent_…` tokens, hashed at rest, per-token and global rate limits, ~256 KB body cap on writes. |

---

## 6. Deviations from the upstream source

The application code is a port of an MIT-licensed upstream project. Where this
repo differs:

- The upstream `src/lib/hosted-identity.ts` shipped the upstream product's own
  support addresses as defaults. It is replaced by `src/lib/brand-identity.ts`,
  which exposes the same function names and reads the same `HOSTED_*` env vars
  but has no baked-in addresses; every value falls back to `RESEND_FROM_EMAIL`.
- The upstream `src/app/seo.ts` was coupled to a blog dataset that is not part of
  this repo. It is replaced by `src/app/site-metadata.ts` with the same exported
  symbols the ported pages use (`siteUrl`, `defaultDescription`,
  `createPageMetadata`, `createFAQJsonLd`, `createBreadcrumbJsonLd`,
  `softwareApplicationJsonLd`).
- The upstream marketing shell, FAQ accordion, JSON-LD tag, pricing cards and
  hero illustration live under neutral names (`page-shell.tsx`,
  `page-header-frame.tsx`, `page-mobile-nav.tsx`, `faq-list.tsx`,
  `structured-data.tsx`, `plan-cards.tsx`, `plan-aware-plan-cards.tsx`,
  `paper-plane-illustration.tsx`), with upstream brand links and blog routes
  removed.
- `/llms.txt` no longer enumerates a blog library, because this repo has none.
- `tsconfig.json` excludes `frontend/`, which is a separate Next.js app (the
  marketing landing page) with its own toolchain and config.
- `src/proxy.ts` is the Next 16 name for what earlier versions called
  `src/middleware.ts`.
