# Project structure

**Last updated: 2026-07-17**

```
ai-lead-generation/
├── cmd/
│   ├── server/           # ★ Live SaaS API (deploy this)
│   ├── migrate/          # Optional CLI migrate
│   ├── localagent/       # Optional user-machine Voyager helper
│   ├── voyagerwatcher/   # Legacy / optional watcher
│   ├── business|market|discovery|research|qualify|contacts|outreach|…
│   └── …                 # Historical engine CLIs
├── internal/
│   ├── clay/             # ★ Clay export, search, hiring, photos helpers
│   ├── store/            # ★ Postgres + migrations (embedded)
│   ├── outbound/         # Ranking / plan helpers
│   ├── linkedin/         # Unipile + browser providers
│   ├── business|campaign|discovery|…  # Engines still used by jobs/CLI
│   └── avatar/           # Optional scrape resolvers (not product default)
├── frontend/
│   ├── dashboard/        # ★ Next.js product UI
│   └── …                 # Marketing site pieces
├── docs/                 # Product + engineering docs
├── Dockerfile            # API image
├── railway.toml
├── go.mod
└── .env.example
```

## What to open first as a new engineer

1. `cmd/server/main.go` — routes + scheduler  
2. `internal/clay/public_api.go` — how leads are found  
3. `internal/store/clay_ingest.go` + `warm_leads.go` — how Contacts fill  
4. `frontend/dashboard/lib/onboarding/actions.ts` — dashboard → API  
5. `docs/new_arc.md` — product arc  

## Migrations

SQL under `internal/store/migrations/*.sql`, applied automatically on server start (`store.Migrate`).
