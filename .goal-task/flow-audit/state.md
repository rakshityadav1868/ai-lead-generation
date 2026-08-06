# Flow audit — live status

**Task:** end-to-end verification of the Scout flow, fix every defect found, ship as one merged PR.
**Phase:** initialization complete; execution not started.
**Baseline:** branch `master` @ `3bfbe23`, ~21 uncommitted files (1623 insertions) — ICP hardening in `src/`, docs, and `frontend/` landing tweaks. All of it ships in the PR.

## Active truth

| Path | Responsibility |
|---|---|
| `.goal-task/flow-audit/todo.md` | Per-stage checks and fixes (see it for item-level state) |
| `docs/02-workflow.md` | Intended user journey (partly stale — Clay-era) |
| `src/lib/lead-qualification.ts` | Person-fit / company-fit hard gates |
| `src/lib/server/llm.ts` | Website analysis, `findPreviewLeads`, scoring, diagnostics |
| `src/lib/server/people-engine.ts` | Discovery + enrichment via Unipile |
| `src/lib/server/automation.ts` | Automation tick: agents, campaigns, outreach |
| `src/proxy.ts` | Middleware routing, local vs hosted auth |

## Environment (verified 2026-08-06)

- App dev server: `next dev` on **:3000** from the repo dir (PID 35218). `APP_BASE_URL=http://localhost:3001` disagrees; Next 16 refuses a second dev server for the same dir, so reuse :3000 or restart on 3001.
- **Hosted auth is active**, not local: `.env` has both Clerk keys, and `isLocalMode()` returns false whenever both are set — `RUN_LOCALLY=TRUE` is overridden. Clerk secret verified live (`/v1/users` returns the owner account).
- **OpenRouter:** key valid, not free tier, no expiry. `total_credits: 5`, `total_usage: 3.97` → **~$1.03 remaining**. Model `deepseek/deepseek-v4-flash`. One diagnostics run costs ~109s of calls; budget the loop accordingly.
- **Unipile: working on the new pro account.** `GET https://api42.unipile.com:17204/api/v1/accounts` → 200, 1 LinkedIn account (`QRmmjxTMQlWnNXHOg9lmag`, "Aarav Sharma", `status_counts.OK: 1`, cookie auth, IN proxy). The previous key returned 503 `errors/no_client_session`; that is resolved.
- **Caffeinated mode is ON** (macOS): `caffeinate -dims`, **PID 51333**, holding `PreventUserIdleDisplaySleep` + `PreventUserIdleSystemSleep`. **Must be killed when the goal completes** (`kill 51333`, verify with `pmset -g assertions`). If that PID is gone or was recycled, find it with `pgrep -fl caffeinate` and kill only the `-dims` one this task started.
- **GitHub:** use the local binary **`/opt/homebrew/bin/gh` only** (v2.88.1, authed `rakshityadav1868`, scopes `repo`/`workflow`). Never a cloud/remote gh.
- Tests: `bun test tests/` → 47/47 pass. `npx tsc --noEmit` → clean except `bun:test` / `Bun` types in `tests/` (missing `@types/bun`).

## Confirmed defect (root-caused, not yet fixed)

**Onboarding lead preview returns 0 leads.** `/api/jobs/llm-diagnostics` → `ok: true`, plain + grounded probes pass, but `preview: fast 0 leads / search 0 leads`. Server log: `[lead-preview] stage=draft-0.7 ms=11529 raw=5 kept=0`.

Cause: `personFitsIcp` (`src/lib/lead-qualification.ts:630`) fails closed when `buyerTitles` is empty, and `WEBSITE_ANALYSIS_FALLBACK` (`src/lib/server/llm.ts:392`) yields empty `buyerTitles`. Pre-WIP `matchesTargetTitle` returned true on an empty list, so the preview still rendered. Any user whose website analysis falls back now gets an empty preview.

Secondary: `[lead-preview] stage=search failed: terminated` (grounded call killed mid-flight).

Fail-closed must stay the default for discovery/agents — an empty ICP there means unfiltered outreach. Only the onboarding preview may relax it, and only via an explicit opt-in.

## Verification constraint

I cannot enter passwords or sign in. `/onboarding?review=1` bypasses middleware but the page itself still redirects to `/login`, so it is not a UI walkthrough. Options, in order: a dev-only test-auth hook, a Clerk session the owner establishes in the preview browser, or API/library-level proof. UI stages stay unproven until one lands — say so explicitly rather than implying a click-through happened.

## Lead-quality target

Test website: **gtm.usekairo.in**. Iterate until previewed leads are genuinely good for that product. If quality is low, do not lower the bar — harden: sharpen the discovery query, tighten the ICP, and add onboarding questions that capture what the website alone cannot. Record each iteration's before/after below.

## Initialization TODO

- [ ] Resolve UI-auth access (test hook or owner-established session), or record API-level proof as the ceiling.

## Next action

Fix the empty-`buyerTitles` preview gate behind an explicit preview-only opt-in, add the regression test, then re-run `/api/jobs/llm-diagnostics`.
