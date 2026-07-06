# PRD Gap Analysis & Implementation Matrix

**Date:** 2026-07-06
**Scope:** Full audit of the repository against PRD Volumes 1–5 (`prd/`).
**Verdict at a glance:** PRD Phase 1 (Business, Market, Discovery, Research) is
**implemented and production-quality**. PRD Phase 2 revenue-activation engines
(post-research Qualification, Contact Discovery, Outreach) were **missing** and
are added by this work. Dashboard/API/SDK, distributed workers, scheduling, and
enterprise security remain roadmap items (Phases 2–4 of the PRD's own roadmap).

---

## 1. Subsystem Audit

| Subsystem | Status | Completion | Notes |
|---|---|---|---|
| Crawler | **Implemented** | ~95% | robots.txt, sitemap, canonical URLs, dedup, priority, retry, markdown conversion, manifest, checkpointed sessions, Postgres + noop storage. Tested. |
| Business Engine | **Implemented** | ~95% | Loader/ranker/token budgeting, 11 parallel extractors, reasoning pipeline (normalize → resolve → infer → calibrate), graph builder + validator, market-position inference, cost tracking. Tested. |
| Market Engine | **Implemented** | ~90% | Planner → DuckDuckGo collection → evidence processing → evidence extraction → deterministic validation (rejects uncited facts) → inference → graph build + validate. Tested. |
| Discovery Engine | **Implemented** | ~90% | Planner (sole ICP generator per PRD), query expansion, search-coverage budget manager, LinkedIn browser automation (chromedp/Firefox), collection, parsing, merge with entity resolution + provenance, signal extraction, lightweight qualification, adaptive loop, incremental fingerprint state, full stage checkpointing/resume. Tested. |
| Research Engine | **Implemented** | ~95% | Rejection-first funnel: intake admission, deterministic ICP rule compilation (cached by ICP hash), typed task planner, tiered evidence gathering with cache, deterministic analyzers, static gates, coverage + reflection loop, committee arbiter (single LLM call) with deterministic citation verification, tier-weighted Go-computed confidence, reports, memory (fingerprint + ICP hash + per-verdict TTL + crash-safe journal). Extensively tested. |
| Qualification (post-research ranking) | **Missing → Implemented in this work** | 0% → 100% | PRD Vol 3 requires ranking research survivors with Priority / Next action / Reasoning / Confidence. Only the pre-research discovery filter existed. New: `internal/qualify` + `cmd/qualify` — fully deterministic (Go, zero LLM calls). |
| Contact Discovery | **Missing → Implemented in this work** | 0% → ~85% | New: `internal/contacts` + `cmd/contacts`. Buying-committee targeting from the planner ICP (read-only), deterministic team-page probing on the company website, one budget-capped LLM extraction per company, deterministic excerpt verification (a contact without verifiable evidence is rejected), memory with TTL, graph overlay with provenance. LinkedIn people-search enrichment deferred (browser stack exists, wiring deferred). |
| Outreach Engine | **Missing → Implemented in this work** | 0% → ~85% | New: `internal/outreach` + `cmd/outreach`. Generates drafts **only for APPROVED companies** (rejection philosophy), one LLM call per company/contact, every message section carries evidence citations verified deterministically against the research report, drafts start `pending_approval`, `-approve` flips status with audit note. Sending is intentionally out of scope (human approval boundary per PRD). |
| Knowledge Graph | **Implemented** | ~90% | Unified typed node/relationship model, validation, dedup, diff, JSON persistence. Extended in this work with Contact / Outreach / Opportunity node + relation types. No graph DB — file-based per current CLI architecture (acceptable; PRD does not mandate a DB). Workspace/Project node types deferred with multi-tenancy. |
| Dashboard / API / SDK / Copilot (Vol 4) | **Missing** | ~5% | CLI covers business/market/discovery/research/qualify/contacts/outreach with checkpointing (PRD "CLI" section satisfied). Web dashboard, REST API, SDK, notifications, collaboration are PRD Phase 2+ platform work — out of scope for this pass (see roadmap). |
| Workers | **Partially implemented** | ~60% | Every engine is independently executable with internal bounded worker pools (extractors, research company workers, signal/prioritization workers). Distributed job queues / DLQs (Vol 5) deferred until a hosted deployment exists. |
| Memory | **Implemented** | ~90% | Discovery memory (adaptive + incremental fingerprint state), research memory (verdict TTLs, evidence cache, journal, runs), now contacts memory. Platform memory (user actions/approvals audit) partially covered by outreach approval audit trail; full version needs the dashboard. |
| Scheduling | **Missing** | 0% | Manual CLI only. Daily/continuous monitoring is PRD Phase 3. All engines are resumable/incremental, so external cron is usable today. |
| Incremental Processing | **Implemented** | ~95% | Fingerprints, checkpoints, TTLs, delta graph updates in crawler/discovery/research; qualification & contacts follow the same pattern. |
| Observability | **Partially implemented** | ~60% | Structured slog logging everywhere, per-engine metrics structs, run metadata journals, LLM cost tracking. No OTLP traces/metrics export — deferred with hosted platform. |
| Security | **Partially implemented** | ~40% | API keys via `.env` (untracked). **Fixed in this work:** tracked LinkedIn `cookies.txt` and compiled binaries removed from git. OAuth/RBAC/multi-tenancy deferred with hosted platform (Phase 4). |
| Infrastructure | **Out of scope (current phase)** | — | Local CLI deployment only; Docker/K8s are PRD Phase 2+ items. |

## 2. Architecture Review Findings

**Preserved (satisfies PRD, do not change):**
- Engine boundaries: `internal/{crawler,business,market,discovery,research}` map 1:1 to PRD engines; each has its own config, metrics, memory, CLI.
- ICP single-source-of-truth: Discovery Planner generates it; Research compiles it read-only into deterministic rules (`internal/research/icprules`). New engines follow the same read-only rule.
- Rejection-first + evidence-first: research verdict starts REJECTED; committee claims die without verifiable citations (`internal/research/verdict/verify.go`).
- Deterministic-Go-over-LLM: gates, coverage, confidence, merge, dedup, verification are all pure Go; LLM calls are budgeted and counted.

**Issues found:**
1. `internal/discovery/engine.go` — 2,064-line `Run()` monolith. Works, checkpointed, tested at boundaries. *Recommendation: refactor into stage structs later; not blocking.*
2. **Dead code:** `internal/discovery/{fit,understanding,collector,search}` are referenced by nothing outside themselves (superseded by the LinkedIn stack and `discovery/qualification`). Kept in place per architecture-preservation instruction; flagged for deletion.
3. Leftover design-note comments in `internal/market/engine.go` (Stage 2 block).
4. **Security:** `cookies.txt` (LinkedIn `li_at` auth cookie) and 38MB of compiled binaries (`business`, `main`) were tracked in git. Fixed: untracked + ignored. **Rotate the LinkedIn cookie — it is in git history.**
5. `.gitignore` had a trailing bare `*.json` (over-broad) and did not cover `.research/`. Fixed.
6. Deprecated `io/ioutil` usage in `internal/discovery/engine.go` (cosmetic).

## 3. Implementation Matrix (gaps only)

| Feature | Status before | Files | Dependencies | Risk | Effort | Priority | Strategy |
|---|---|---|---|---|---|---|---|
| Post-research Qualification | Missing | `internal/qualify/*`, `cmd/qualify` | research-graph.json + reports | Low (pure Go) | S | **P0** | Deterministic scorer over research verdicts/evidence; graph overlay; tested |
| Contact Discovery | Missing | `internal/contacts/*`, `cmd/contacts` | qualified output, ICP (read-only), gather fetcher | Medium (web variance) | M | **P0** | Probe team pages → LLM extract → deterministic excerpt verification → memory + graph overlay |
| Outreach | Missing | `internal/outreach/*`, `cmd/outreach` | research reports, contacts | Low-Medium | M | **P0** | Approved-only guard, cited drafts, verification, pending_approval workflow |
| Graph types for above | Missing | `internal/graph/types.go` | — | Low | XS | **P0** | Additive node/relation types + validation |
| Security hygiene | Broken | `.gitignore`, git index | — | Low | XS | **P0** | Untrack secrets/binaries |
| REST API + Dashboard | Missing | future `cmd/server` | all artifacts | Medium | L | P1 | Read-only JSON API over artifacts, then UI |
| Scheduling / continuous monitoring | Missing | future | API layer | Medium | M | P2 | External cron now; built-in scheduler with backoff later |
| Distributed queues/workers | Missing | future | hosted infra | High | XL | P3 | Only meaningful with hosted deployment |
| OAuth/RBAC/multi-tenancy | Missing | future | hosted infra | High | XL | P3 | Workspace isolation model per Vol 5 |
| OTLP traces/metrics export | Missing | future | — | Low | S | P2 | Wrap existing metrics structs |

## 4. Roadmap

- **Phase A (this work):** Graph type extensions → Qualification → Contact Discovery → Outreach → tests → docs. Each is a complete vertical slice with CLI, memory, metrics, and graph output. Result: the full PRD pipeline `Website → … → Research → Qualification → Contacts → Outreach` runs end-to-end locally.
- **Phase B:** Read-only REST API (`/api/business|market|discovery|research|opportunities|contacts|outreach|reports`) + minimal dashboard page; OTLP export.
- **Phase C:** Scheduler (daily/continuous), notifications, re-research triggers.
- **Phase D:** Hosted platform: workspaces, OAuth/RBAC, queues, integrations (HubSpot/Slack/…), SDK.

## 5. Intentional deviations from the PRD

- **No web dashboard yet** — the CLI + JSON artifacts satisfy the explainability requirements; the dashboard is the PRD's own Phase 2.
- **Outreach never sends** — generation + human approval only; sending requires integrations (Phase 2) and is gated on approval per PRD "Human approval for outbound actions".
- **Contact discovery uses website evidence first** — LinkedIn people-search enrichment is deferred to keep browser-session usage (and detection risk) opt-in; the engine's evidence model already supports it.
- **File-based knowledge graph** — the PRD's graph model is honored as typed JSON; a graph database is an infrastructure decision deferred to the hosted phase.
