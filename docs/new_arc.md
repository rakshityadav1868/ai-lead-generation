# Product arc (current)

**Last updated: 2026-07-17**  
**Supersedes:** older “Voyager Watcher as primary discovery” narrative in earlier revisions of this file.

## One-liner

**Clay finds people. LinkedIn sends invites/messages. Postgres stores truth.**

## Goals

- Warm ICP people in Contacts minutes–hours after launch (Clay credits + search limits apply)  
- Protect LinkedIn accounts: discovery never burns the user’s session  
- Safe outbound caps when automation is turned on  
- Manual messaging first-class for warmup  

## Architecture

```
Onboarding (dashboard)
  business → goals → ICP → launch
                            │
                            ▼
                   Go API launch / mixed job
                            │
                            ▼
                   Clay Public API (people search)
                     job_change | hiring | icp_match
                            │
                            ▼
                   Ingest → people + contacts
                   photo = unavatar(linkedin slug)
                            │
              ┌─────────────┴─────────────┐
              ▼                           ▼
        Contacts UI                 Optional outbound
        (manual message)            Unipile + invite queue
                                    10 invites / 10 msgs / 24h
```

## What changed vs early 2026 “intent signals / Voyager” arc

| Topic | Old (watcher-first) | Now |
|-------|---------------------|-----|
| Lead source | Voyager / local agent cookies | **Clay Public API** |
| LI cookie for discovery | Yes (risky) | **No** |
| Signal kinds | job_change, hiring, competitor, … | job_change, hiring, **icp_match** (default mix) |
| Photos | unavatar / scrape experiments | **unavatar** (no scrape default) |
| After launch UX | long discovery wait UI | Agent / contacts |
| Auto-outreach | evolving | **Off + dry-run by default** |

The Voyager watcher / `localagent` code paths remain for optional or historical use; they are **not** the documented product default.

## Cadence

| Loop | Interval | Target |
|------|----------|--------|
| Discovery batch | ~14h | ≥~35 new unique people |
| Invite window | ~24h pacing | ≤~10 invites / account / 24h |
| First messages | after accept + delay | ≤~10–11 / 24h |

## Account safety policy (product)

1. New LinkedIn: **manual** outreach + real usage warmup  
2. Do not enable auto-invite on day one  
3. Never raise caps to “hit quota” on a cold account  
4. One human session / Unipile account per user  

## Related code

- `internal/clay/*`  
- `cmd/server/outbound_*.go`, `scheduler.go`  
- `frontend/dashboard` agent + contacts  

## Related docs

- [07-discovery.md](07-discovery.md)  
- [13-outbound-automation.md](13-outbound-automation.md)  
- [railway-deploy.md](railway-deploy.md)  
