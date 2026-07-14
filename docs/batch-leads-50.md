# 50 quality leads / 12–14h batch

## Goal
Every **12–14 hours**, one batch run should produce **≥50 ICP warm leads** across all 5 signals:

1. competitor_engagement  
2. pain_post  
3. hiring  
4. job_change  
5. funding  

Quality rules still apply: no competitor/peer staff (Apollo, Factors.ai, …), no junk names, ICP title match.

## How to run

```bash
# Recommended production batch (cron every 12–14h)
export VOYAGER_USE_ENV_COOKIES=1   # use BACKUP/SYSTEM li_at pool
export VOYAGER_BATCH_TARGET_LEADS=50
export VOYAGER_BATCH_MAX_HOURS=14
export VOYAGER_DAILY_READS=200
export VOYAGER_MIN_GAP_SEC=6
export VOYAGER_MAX_GAP_SEC=12

go run ./cmd/voyagerwatcher -batch
# exit 0 = hit target; exit 2 = under target at deadline
```

Cron example (every 13 hours):

```cron
0 */13 * * * cd /path/to/ai-lead-generation && /usr/local/go/bin/go run ./cmd/voyagerwatcher -batch >> /var/log/voyager-batch.log 2>&1
```

## Capacity math (why multiple cookies)

| Accounts | Gap | Reads/account/14h (cap) | Est. API calls | Est. ICP leads @ 8–15% |
|----------|-----|-------------------------|----------------|-------------------------|
| 1        | 8s  | 200                     | ~200           | **16–30** (hard to hit 50) |
| 3        | 8s  | 200                     | ~600           | **48–90** ✓ |
| 5        | 8s  | 200                     | ~1000          | **80–150** ✓ |

**Rule of thumb:** need **~3–5 LinkedIn logins** in the pool to safely land 50 quality leads per window.  
One `li_at` alone is not enough without either burning the account or lowering quality.

Add cookies via:

- App onboarding (multiple users), and/or  
- `.env`: `LINKEDIN_BACKUP_LI_AT_1=…` + `VOYAGER_USE_ENV_COOKIES=1`

## What `-batch` does
1. Seeds ~10 competitor company jobs + pain keywords + hiring/job_change/funding  
2. Unlocks all jobs for claiming  
3. Polls with account pacing until **50 leads** or **14h**  
4. Logs capacity estimate + whether target was hit  

## Quality floor (will not be dropped for volume)
- Peer staff (Factors, Apollo, ZoomInfo, …) never promote  
- ICP title match required  
- No forged funding/job-change comment text  

If volume is low, **add accounts / competitors**, don’t zero the gap.
