# Local agent architecture (no cookie on server)

## Problem with the old model

```
User cookie → stored in Postgres (onboarding_states.linkedin_li_at)
           → cmd/voyagerwatcher on OUR server
           → LinkedIn Voyager from OUR IP
```

That centralizes risk: our machine / IP / multi-account thrash looks like a farm.

## Correct model

```
┌──────────────────────────── USER MACHINE ────────────────────────────┐
│  LINKEDIN_LI_AT  (env / browser only — NEVER uploaded)               │
│  cmd/localagent                                                       │
│       │                                                               │
│       ├── GET  cloud /v1/local-agent/jobs     (what to search)        │
│       ├── HTTP LinkedIn Voyager               (from USER IP)          │
│       └── POST cloud /v1/local-agent/findings (names/urls only)       │
└───────────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌──────────────────────────── OUR SERVER ──────────────────────────────┐
│  watcher_jobs, linkedin_signals, people/contacts                       │
│  NO li_at column required for this path                                │
│  Auth: LOCAL_AGENT_TOKEN (not a LinkedIn cookie)                       │
└───────────────────────────────────────────────────────────────────────┘
```

## Run (user machine)

```bash
# Server (cloud or localhost) — set a random token, NOT a LinkedIn cookie
export LOCAL_AGENT_TOKEN="$(openssl rand -hex 24)"
go run ./cmd/server

# User laptop — same token; cookie stays local
export LOCAL_AGENT_TOKEN=...   # same as server
export LINKEDIN_LI_AT=...      # from browser DevTools — local only
export GO_API_URL=http://localhost:8090
go run ./cmd/localagent -once   # or without -once for continuous
```

## API

| Method | Path | Body / query | Cookie? |
|--------|------|--------------|---------|
| GET | `/v1/local-agent/campaign` | — | never |
| GET | `/v1/local-agent/jobs?campaign_id=&limit=` | — | never |
| POST | `/v1/local-agent/findings` | findings JSON | **rejected** if `li_at` present |

## Product next steps

1. Settings UI: “Download / run local agent” + generate `LOCAL_AGENT_TOKEN` per user  
2. Stop saving `linkedin_li_at` in Postgres for discovery (email label only)  
3. Optional: browser extension that does the same as `cmd/localagent`  
4. Keep `cmd/voyagerwatcher` only for dry-run / legacy ops — not multi-tenant production  

## Safety

- Gaps 45–90s on local agent defaults  
- One account per user machine  
- Disclose: automation uses **their** LinkedIn session and can trigger restrictions  
