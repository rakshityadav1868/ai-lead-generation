# Warm leads batch (user-cookie, safe pace)

## Goal

One batch window (~**1 hour**): aim for **35** quality ICP warm leads, then **stop**.  
Next batch no sooner than **14 hours** later.

Signal priority (claim + quality):

1. **job_change** — current role start ≤ **150 days** (profile-verified)  
2. **hiring** — real hiring **post** proof  
3. **competitor_engagement** — comment on competitor post  
4. **pain_post** — real problem post  
5. **funding** — raise language post  

## Production model

- **Only user cookie** (`onboarding_states.linkedin_li_at`)
- `VOYAGER_USE_ENV_COOKIES=0`
- Gaps **20–35s**, search **≤10/day / ≤240/month**, total GETs **≤120/day**
- Cookie change in Settings → hot-reload (~2 min), avoid restart thrash

## How to run

```bash
# One safe window then exit (recommended)
go run ./cmd/voyagerwatcher -batch

# Force re-run before 14h (dev only)
VOYAGER_FORCE_BATCH=1 go run ./cmd/voyagerwatcher -batch
```

Cron every 14h:

```cron
0 */14 * * * cd /path/to/ai-lead-generation && /usr/local/go/bin/go run ./cmd/voyagerwatcher -batch >> /var/log/voyager-batch.log 2>&1
```

## Env (see `.env`)

| Knob | Value |
|------|--------|
| `VOYAGER_BATCH_TARGET_LEADS` | **35** |
| `VOYAGER_BATCH_MAX_HOURS` | **1** |
| `VOYAGER_BATCH_INTERVAL_HOURS` | **14** |
| `VOYAGER_JOB_CHANGE_MAX_DAYS` | **150** |
| `VOYAGER_MIN_GAP_SEC` / `MAX` | **20** / **35** |

## Capacity (1 cookie, ~1h, 25s avg gap)

≈ 100–140 GETs/hour theoretical; with search caps and verifies, **35 quality leads** is ambitious but better than 50. Under-target is exit code 2 (cron can alert).
