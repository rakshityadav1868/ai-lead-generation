# HTTP API (Go `cmd/server`)

**Last updated: 2026-07-17**  
Base URL local: `http://localhost:8090`  
Health: `GET /v1/health` → `{"status":"ok"}`

The Next.js dashboard calls these routes from server actions (`GO_API_URL`). CORS allows browser origins when needed.

## Health

| Method | Path | Notes |
|--------|------|--------|
| GET | `/v1/health` | Liveness |

## Onboarding / pipeline jobs

Async pattern: `POST` returns `{ "job_id" }`, poll `GET /v1/jobs/{id}`.

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/v1/business/analyze` | Website → business profile |
| POST | `/v1/campaign/suggest` | Campaign suggestions |
| POST | `/v1/campaign/strategy` | Strategy job |
| POST | `/v1/icp/generate` | ICP generation |
| POST | `/v1/plan/generate` | Plan generation (if used) |
| POST | `/v1/discovery/run` | Discovery job (legacy shape; product uses Clay path) |
| POST | `/v1/agent/launch` | Launch agent + Clay seed |
| POST | `/v1/discovery/run-mixed` | 14h-style mixed Clay batch |
| GET | `/v1/jobs/{id}` | Job status / result |
| POST | `/v1/jobs/{id}/cancel` | Cancel one job |
| POST | `/v1/jobs/cancel-user` | Cancel user’s jobs (logout) |

## Clay

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/v1/clay/export` | ICP → export JSON |
| POST | `/v1/clay/ingest` | Ingest `PersonLead[]` |
| POST | `/v1/clay/run` | Export + find + ingest |
| POST | `/v1/clay/photos` | Optional webhook photo push |

## Avatars

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/v1/avatar?linkedin=` | Resolve unavatar URL for slug |
| POST | `/v1/avatar/backfill` | Set unavatar `photo_url` for campaign people missing photos |

## LinkedIn connect (Unipile)

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/v1/linkedin/connect/link` | Hosted auth link |
| POST | `/v1/linkedin/connect/notify` | Unipile callback |
| GET | `/v1/linkedin/connect/status` | Connected? |
| POST | `/v1/linkedin/disconnect` | Disconnect |

## Outbound automation

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/v1/linkedin/invite` | Invite run |
| POST | `/v1/linkedin/invites/run-window` | Claim/send invite window |
| POST | `/v1/linkedin/accepts/check` | Accept probing |
| GET | `/v1/agent/outbound-flags` | Read flags |
| POST | `/v1/agent/outbound-flags` | Update flags |
| GET | `/v1/linkedin/meter` | 24h usage / queue depth |
| POST | `/v1/outreach/{id}/approve` | Approve draft |
| POST | `/v1/outreach/{id}/reject` | Reject draft |

## Local agent (optional, not default discovery)

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/v1/local-agent/campaign` | Campaign for local agent |
| GET | `/v1/local-agent/jobs` | Claim jobs |
| POST | `/v1/local-agent/findings` | Push findings |

## Auth

Most routes assume a trusted internal/dashboard network. Production: put API behind private networking or add auth as needed. User identity for multi-tenant data is enforced in the **dashboard SQL** (`user_id` on campaigns) and job payloads that include campaign/user IDs.

## Env required for API

See `.env.example`: `DATABASE_URL`, LLM keys, `CLAY_*`, optional `UNIPILE_*`.  
`PORT` or `SERVER_ADDR` for listen address (Railway uses `PORT`).
