# Batch sizing and signal mix

**Last updated: 2026-07-17**

## Target

Each discovery run aims for about **35–50 unique people** with personal LinkedIn URLs, depending on Clay plan limits (free often caps **50 results per search_id**).

Env:

- `CLAY_MAX_LEADS` (default ~50)  
- `CLAY_MAX_PER_SEARCH` (default 50)  

## Why not “only job_change”

Job-change inventory for a tight ICP exhausts over a 30-day always-on plan. Product uses a **rotating mix**:

1. **job_change** — role started within ≤150 days  
2. **hiring** — company hiring ICP titles; proof URL preferred  
3. **icp_match** — Matches your ICP (title fit without job-change window)  

Weights favor job_change on some runs and hiring on others (see `outbound` plan / public_api allocation). Deficit reallocation fills toward the batch target.

## Cadence

- Scheduler: about every **14 hours** when leads sourcing is enabled and agent is running  
- Contacts: **append-only**; already-seen LinkedIn URLs are not double-counted as “new”

## Outbound top-N

Separately from discovery, outbound nominates roughly **top 10** warm contacts into `linkedin_invites` for the invite window (not the same as “50 discovery leads”).

## Ops

If batches are small:

1. Widen ICP titles / regions  
2. Check Clay credits and `/me` auth  
3. Inspect soft errors in launch / mixed job result `clay_note`  
