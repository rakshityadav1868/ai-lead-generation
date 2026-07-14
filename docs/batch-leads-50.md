# Warm leads batch (user-cookie, safe pace)

## Goal
Fill ICP warm leads across the 5 signals over a **safe window** (default up to **48h**):

1. competitor_engagement  
2. pain_post  
3. hiring  
4. job_change  
5. funding  

Quality rules still apply: no competitor/peer staff, no junk names, ICP title match.

**UI:** agent is **Active · watching** — matches stream into Contacts **one by one**. Do not raise HTTP rate to force a 8h fill.

## Production model

- Each campaign runs only on its **owner’s** `onboarding_states.linkedin_li_at`
- Budget/gap apply to **every HTTP GET** (not each job)
- Scale = more users with connected LinkedIn, not shared BACKUP thrash
- `VOYAGER_USE_ENV_COOKIES=1` is an **ops escape hatch only**

## How to run

```bash
# Safe defaults (also applied by -batch when env unset)
export VOYAGER_USE_ENV_COOKIES=0
export VOYAGER_BATCH_TARGET_LEADS=50
export VOYAGER_BATCH_MAX_HOURS=48
export VOYAGER_DAILY_READS=80
export VOYAGER_MIN_GAP_SEC=45
export VOYAGER_MAX_GAP_SEC=90
export VOYAGER_BURST_CAP=8
export VOYAGER_JOBS_PER_TICK=2
export VOYAGER_MAX_POSTS=2

go run ./cmd/voyagerwatcher -batch
```

Cron example (every 14 hours; force only if you accept re-run risk):

```cron
0 */14 * * * cd /path/to/ai-lead-generation && /usr/local/go/bin/go run ./cmd/voyagerwatcher -batch >> /var/log/voyager-batch.log 2>&1
```

## Capacity math (safe HTTP)

| Accounts (users) | Gap | GETs/account/day | Est. HTTP/day | Notes |
|------------------|-----|------------------|---------------|--------|
| 1 user           | 45s | 80               | ~80           | Slow fill; stream UI |
| 5 users          | 45s | 80 each          | ~400          | Isolation preserved |
| 1 cookie, 180 “jobs”, 7s gap | — | — | **unsafe** (previous ban pattern) |

**Rule of thumb:** never trade gap/budget for speed. Add tenants/cookies, not RPS.

## What `-batch` does
1. Seeds jobs from the launched agent / campaign  
2. Unlocks jobs for claiming  
3. Polls with **per-GET** pacing until target leads or max hours  
4. Each job uses **only that campaign’s owner cookie**

## Quality floor (will not be dropped for volume)
- Peer staff (Factors, Apollo, ZoomInfo, …) never promote  
- ICP title match required  
- No forged funding/job-change comment text  
