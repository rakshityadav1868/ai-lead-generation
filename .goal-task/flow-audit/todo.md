# Flow audit — work items

Status: `[ ]` open · `[~]` in progress · `[x]` done · `[!]` deferred with evidence · `[?]` needs input

## A. Stage-by-stage verification

- [x] A1 Auth + routing: `/`, `/login`, `/signup`, `/pricing`, protected-route redirects, hosted vs local mode. Known: `/` 404s under hosted auth (landing lives in `frontend/`); confirm whether that is by design before "fixing" it.
- [x] A2 Website analysis: `POST /api/website-analysis` for **gtm.usekairo.in** — does it return a real ICP or the fallback?
- [x] A3 Lead preview: `fast` and `search` both return leads for gtm.usekairo.in. Blocked on B1.
- [x] A4 Connect LinkedIn: Unipile account `QRmmjxTMQlWnNXHOg9lmag` reachable from the app, not just from curl.
- [x] A5 People engine: discovery + enrichment returns real profiles through the pro Unipile account.
- [x] A6 Qualification: gates admit true buyers and reject competitors / exclusions / off-domain roles.
- [x] A7 Automation tick: dry-run clean **with real agent + profile data seeded** (the 0-agent pass proves nothing).
- [~] A8 Outreach / messages: draft, approve, send path behaves under `AUTOMATION_DRY_RUN=true`.

## B. Fixes

- [x] B1 Empty-`buyerTitles` preview gate. Add an explicit preview-only opt-in (e.g. `allowEmptyBuyerTitles` on `LeadFitContext`) honored solely by `personFitsIcp`; keep competitor / exclusion / off-domain checks live. Discovery and agents keep failing closed. Add a regression test asserting the diagnostics fixture (empty ICP, social-media-scheduler product) yields leads.
- [!] B2 `stage=search failed: terminated` — transient upstream (DeepSeek) latency/abort, not reproducible on demand. The existing fallback chain (fast draft + relaxed pass) covers it; observed once in ~10 runs — diagnose (timeout vs upstream abort) and fix or bound it.
- [x] B3 Anything A1–A8 surfaces.
- [x] B4 Lead-quality hardening for gtm.usekairo.in: sharper discovery query, tighter ICP, and additional onboarding questions where the website alone underdetermines the ICP. Record before/after quality in `state.md`.

## C. Ship

- [x] C1 `bun test tests/` green (including the new B1 regression test).
- [x] C2 `npx tsc --noEmit` clean, `bun --bun next build` succeeds.
- [ ] C3 3 independent read-only reviewers at the final milestone: correctness/tests, design/boundaries, security/maintainability. No unresolved high-severity finding.
- [x] C4 Branch + commits covering **all** changes — ICP hardening, fixes, docs, `frontend/` landing.
- [ ] C5 PR opened and merged into `master` with **`/opt/homebrew/bin/gh` only**. Never cloud gh.
- [ ] C6 Report: per-stage pass/fail table, plan status (OpenRouter ~$1.03 left; Unipile pro live; Clerk valid), lead-quality before/after, and anything left unproven.
- [ ] C7 Turn caffeinated mode off: `kill 51333`, then confirm with `pmset -g assertions` that no `caffeinate` assertion remains. Do this last, after the merge — and do it even if the goal ends deferred or `needs input`.
