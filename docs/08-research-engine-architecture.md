# Research Engine — Technical Architecture (v2, approved direction)

> Status: **v2 — review feedback incorporated; implementation in progress.**
> Companion to the product spec in `05-research-engine.md`, adapted to one governing principle:
> **Discovery maximizes recall. Research maximizes precision. Rejection is the default outcome.**
>
> v2 changes from review:
> 1. No blind web search — a **Research Planner** produces typed Research Tasks; only tasks execute.
> 2. **Evidence tiers** (T1 official/LinkedIn, T2 GitHub/blog/press, T3 news/DBs/reviews) — confidence
>    comes from evidence *quality*, not count.
> 3. **Reflection loop** — a missing dimension triggers one targeted re-search before rejection.
> 4. **Research Memory** — companies researched recently are never re-researched.
> 5. Arbiter prompt reframed as a **skeptical investment committee**.
> 6. First-class **Research Report** (exec summary → ICP match → evidence → buying signals →
>    negative signals → risks → open questions → verdict) — powers dashboard/outreach/Ask-AI.
> 7. Core reframe: **Research → Evidence Graph → Research Report → Verdict.**
>    Evidence is the asset; the verdict is disposable and re-derivable.

---

# Part 1 — The Existing System (as built today)

## 1.1 Pipeline & data flow

Four standalone engines, each a separate binary under `cmd/`, communicate exclusively
through serialized `graph.KnowledgeGraph` JSON files:

```
Website URL
   ↓
cmd/crawler      → CrawlSession (raw markdown pages)
   ↓
cmd/business     → business-graph.json   (Business Knowledge Graph)
   ↓
cmd/market       → market-graph.json     (Market Knowledge Graph = business graph enriched)
   ↓
cmd/discovery    → discovery-graph.json  (Discovery Graph: candidate_company nodes)
   +  .discovery/planner.json            (SDR Planner strategy — contains the ICP)
   +  .discovery/discovery_state.json    (incremental state, fingerprints)
```

## 1.2 Engine responsibilities

| Engine | Package | Responsibility | LLM usage |
|---|---|---|---|
| Crawler | `internal/crawler` | Fetch vendor website → clean markdown. Zero reasoning. | none |
| Business | `internal/business` | 11 concurrent extractors + reasoning pipeline → Business KG | heavy, batched |
| Market | `internal/market` | Planner → DuckDuckGo search → collector → evidence validation → inference → Market KG | per-stage |
| Discovery | `internal/discovery` | SDR Planner (generates **the ICP**) → Query Expansion → LinkedIn search/collect (browser) → Merge/dedup → Adaptive loop → Incremental change detection → Signal Extractor → Lead Qualification screen → Discovery Graph | planner + per-company |

## 1.3 Load-bearing shared infrastructure

- **`internal/graph`** — unified KG model with deterministic IDs, `MergeGraphs`, `Deduplicate`,
  `Validate`; node types `evidence`/`inference` and relations `SUPPORTED_BY`, `CONTRADICTS`,
  `CONFIRMS`, `MATCHES_ICP`, `HAS_EVIDENCE` already reserved for research-shaped data.
- **`internal/business/llm`** — provider-agnostic `llm.Provider` + `WithRetry` + `TokenUsage`.
- **`internal/market/search`** — keyless DuckDuckGo HTML search (Yahoo fallback).
- **`internal/market/evidence`** — canonical evidence record + `SourceType`/authority model.
- **`internal/crawler/cleaner` + `internal/crawler/markdown`** — HTML → clean markdown.
- **Checkpoint pattern** — hidden per-engine dir + per-stage JSON + `-resume`.
- **Incremental pattern** — stable IDs (`merge.ResolveStableID`), SHA-256 fingerprints,
  NEW/UPDATED/UNCHANGED/STALE, `runs.json`.
- **Concurrency pattern** — bounded worker pools, jobs/results channels, deterministic reassembly.

## 1.4 The ICP — single source of truth

Generated once by the Discovery SDR Planner (`internal/discovery/planner`) from Business +
Market graphs; lives in `types.PlannerStrategy` (`CustomerUnderstanding`,
`BusinessUnderstanding`, `DiscoveryDimensions`, `DiscoveryHypotheses`); checkpointed at
`.discovery/planner.json`. **Research consumes it verbatim, read-only, and never regenerates,
rewrites, or enriches it.**

---

# Part 2 — Research Engine Design (v2)

## 2.0 Position in the pipeline & core reframe

```
discovery-graph.json ────┐
.discovery/planner.json ──┤  (ICP, read-only)
business-graph.json ─────┤
market-graph.json ───────┘
        ↓
   cmd/research
        ↓
   ┌────────────────────────────────────────────────┐
   │  Research  →  EVIDENCE GRAPH  →  RESEARCH      │
   │               (the asset)        REPORT        │
   │                                    ↓           │
   │                                 VERDICT        │
   │                              (disposable)      │
   └────────────────────────────────────────────────┘
        ↓
   research-graph.json + .research/ (memory, evidence cache, reports)
        ↓
   Qualification Engine → Contact Discovery → Outreach   (future flow — contacts are
                                                          discovered AFTER research, not
                                                          directly from Discovery)
```

Everything the engine learns is persisted as evidence + findings **even for companies
rejected at the first gate**. Verdicts are pure functions of (evidence graph, ICP); if the
ICP changes or rules improve, verdicts are re-derived without re-fetching the world.

**Boundary contract (no duplicated responsibilities):**

| Concern | Discovery | Discovery-Qualification screen | **Research** | Qualification (future) |
|---|---|---|---|---|
| Find companies | ✅ | | ❌ | |
| Cheap triage on discovery metadata | | ✅ (acts as Research's admission filter) | ❌ | |
| Plan + gather per-company evidence | | | ✅ | ❌ |
| Validate against ICP, reject aggressively | | | ✅ | |
| Weight signals, timing, final ranking | | | ❌ | ✅ |
| Generate/modify the ICP | ✅ (Planner) | | ❌ **never** | ❌ |

## 2.1 Philosophy → mechanism

| Principle | Mechanism |
|---|---|
| Rejection is the default | Zero-state verdict is `REJECTED`; a company must survive every stage to change state. |
| Approval needs overwhelming evidence | Deterministic **Approval Contract**: min verified cited evidence, min independent sources, min Tier-1 share, coverage threshold, zero unresolved hard negatives, committee approval whose every claim cites verifiable evidence IDs. |
| Absence of evidence favors rejection | **Coverage Gate** after the reflection retry: still-uncovered required dimension → `INSUFFICIENT_EVIDENCE` (strict mode: `REJECTED`). |
| No random searching | **Research Planner** emits typed `ResearchTask`s (pricing, hiring, founder, customers, funding, tech). Only tasks execute; every company has the same bounded task budget → uniform, predictable cost. |
| Evidence quality over quantity | **Tier model** (§2.4): confidence derives from the best tier supporting each dimension, not from how many pages were found. |
| Reflect before rejecting on gaps | **Reflection loop**: gap → targeted gap-tasks → one retry → still missing → reject. |
| Never repeat work | **Research Memory**: fresh verdicts (fingerprint + ICP hash + TTL) are served from memory; cached evidence pages are reused within TTL. |
| Minimize LLM calls | LLM in exactly two places: 1 ICP RuleSet compile per ICP hash (cached), 1 committee call per company that survives all deterministic stages. |
| AI generates evidence, not confidence | Committee outputs claims + evidence IDs; confidence computed in Go from tiers, source diversity, agreement/contradiction. |
| Explainability | Machine-readable `Reason` codes bound to evidence IDs; `DecidedBy` records which stage killed a company. |

## 2.2 The rejection funnel (per-company pipeline)

```
                                        cost         typical survivors (of 1000 discovered)
S0  Intake + Memory lookup              free         ~400  (NEW/UPDATED + ShouldResearch; fresh verdicts served from memory)
S1  Static Gates                        free         ~250  (RuleSet vs discovery metadata)
S2  Liveness Probe                      1–2 HTTP     ~220  (dead site / parked domain → REJECT)
S3  Research Planner                    free         ~220  (dossier + RuleSet + coverage → typed ResearchTasks)
S4  Task Execution                      ~8–12 HTTP   ~220  (execute ONLY planned tasks → tiered EvidenceRecords)
S5  Deterministic Analysis              free         ~220  (scanners → Findings with dimension + polarity)
S6  Evidence Gates                      free         ~120  (hard refuting findings → REJECT)
S7  Reflection Loop (once)              ~2–4 HTTP    ~120  (gaps → gap-tasks → re-execute → re-analyze)
S8  Coverage Gate                       free         ~90   (post-reflection gaps → INSUFFICIENT / REJECT)
S9  Investment-Committee Verdict        1 LLM call   ~40   (committee argues to reject; approval must overcome it)
S10 Citation Verification               free         ~35   (uncited/unverifiable claims struck; contract re-checked)
S11 Confidence + Research Report        free         ~35 APPROVED
```

Evidence and findings gathered up to the point of death are **always** persisted to the
evidence graph and memory — a company rejected at S6 still leaves behind its evidence asset.

### Stage responsibilities

**S0 — Intake + Memory (`intake`, `memory`)** Load inputs; admit `candidate_company` nodes with
discovery decision ∈ `AdmitDecisions` (default `HOT_LEAD`, `QUALIFIED`). Memory hit
(fingerprint + ICP hash unchanged, TTL fresh) → verdict + report served from memory, zero work.

**S1 — Static Gates (`gates`)** Pure functions over dossier + `RuleSet`: employee range,
geography allow/block, industry allow/block, business-model block (agency/consultancy/edu),
Market-Graph `negative_target` matches. Each failure emits a `Reason` traced to its ICP field.

**S2 — Liveness Probe (`gather`)** HEAD/GET with redirect resolution; detects NXDOMAIN,
parked/for-sale pages, soft-404s. Dead product surface → REJECT.

**S3 — Research Planner (`planner`)** *Deterministic* (no LLM). Input: dossier + RuleSet +
current coverage. Output: typed tasks, each with an objective dimension:

| Task | Objective | Executor |
|---|---|---|
| `fetch_website_pages` | identity, business_model, technology | fetch /, /pricing, /about, /customers, /careers, /docs, /blog (discovered from homepage links) |
| `search_pricing` | business_model | `"<company>" pricing` |
| `search_hiring` | buying_signal, scale | `"<company>" careers OR hiring` |
| `search_founder` | identity, pain | `"<company>" founder OR CEO` |
| `search_customers` | industry, business_model | `"<company>" customers OR case study` |
| `search_funding` | scale, buying_signal | `"<company>" funding OR raised` |
| `search_tech` | technology | `"<company>" <top ICP technologies>` |

The planner selects only tasks whose objective dimensions are required by the RuleSet and not
already covered; budget-capped (`MaxTasksPerCompany`). Every company costs the same bounded
amount. `PlanGaps(gaps)` produces the reflection round's targeted subset.

**S4 — Task Execution (`gather`)** Executes only planned tasks through rate-limited executors
(website fetcher reusing `crawler/cleaner`+`markdown`; searcher reusing `market/search`).
Output normalized to `EvidenceRecord` with **tier**, content hash, and written to the
evidence cache before analysis.

**S5 — Deterministic Analysis (`analyze`)** Pure scanners → `Finding`s: pricing-page detection,
hiring, funding, geography extraction, employee corroboration, technology mentions (seeded
from `DiscoveryDimensions`), competitor/vendor mentions, agency-portfolio detection,
staleness, customer-evidence.

**S6 — Evidence Gates (`gates`)** Refuting finding on a hard dimension (business model,
geography, scale) backed by Tier-1/Tier-2 evidence → REJECT.

**S7 — Reflection Loop (engine + `planner`)** Coverage gaps on required dimensions do **not**
reject immediately: `PlanGaps` → execute → re-analyze. Exactly one retry
(`MaxReflectionRounds` = 1).

**S8 — Coverage Gate (`gates`)** Post-reflection: still-uncovered required dimension →
`INSUFFICIENT_EVIDENCE` (StrictnessHigh: `REJECTED`). Missing data is never neutral.

**S9 — Investment-Committee Verdict (`verdict`)** The only per-company LLM call. Framing:

> *You are a skeptical investment committee. You lose money every time you approve a company
> that is not a real fit. Your job is to find reasons to reject. Approval is extremely rare
> and must be justified with cited evidence.*

Input: verbatim planner ICP structs + dossier + top-K tier-ranked evidence snippets. Output
(JSON): executive summary, per-dimension assessment (`aligned|misaligned|unknown`), buying
signals, negative signals, risks, open questions, rejection arguments, optional approval
argument — **every claim carries `evidence_ids`**. No confidence numbers, no scoring rubric.

**S10 — Citation Verification (`verdict`)** Strike any claim whose evidence IDs don't resolve
or whose quote isn't a substring of the cited page; re-check the Approval Contract on what
survives. Contract unmet → `REJECTED` (`unverified_claims` / `contract_not_met`).

**S11 — Confidence + Report (`confidence`, `report`)** Tier-weighted confidence; assemble the
full `ResearchReport`; write graph nodes, memory, journal.

## 2.3 ICP consumption — the RuleSet compiler

One LLM call **per ICP hash** (not per company, not per run) compiles
`PlannerStrategy.{BusinessUnderstanding, CustomerUnderstanding, DiscoveryDimensions}` +
Market-Graph `negative_target` nodes into a deterministic `RuleSet` (employee ranges,
geo/industry/business-model allow/block keyword sets, required dimensions, negative
keywords). Cached at `.research/rulesets/<icp-hash>.json`. Market-graph negative targets are
*also* merged in deterministically (belt and braces). The RuleSet is a derived artifact —
the ICP itself is never modified and is passed verbatim to S9.

## 2.4 Evidence tier model

| Tier | Sources | Weight |
|---|---|---|
| **T1** | Candidate's own website (incl. docs/pricing/careers pages & subdomains), LinkedIn | 1.0 |
| **T2** | GitHub, blogs, press releases | 0.7 |
| **T3** | Crunchbase/investor DBs, news, Reddit, review sites, everything else | 0.4 |

- Tier assignment is deterministic (`gather.TierFor(companyDomain, url)`), layered on the
  existing `evidence.SourceType` classification.
- **Confidence = quality, not count**: each dimension scores by the *best* tier supporting
  it (contradictions subtract); overall confidence is the coverage-weighted mean plus a
  small capped diversity bonus. 10 Tier-3 pages can never outrank 1 Tier-1 page.
- The Approval Contract requires a minimum Tier-1 share among cited evidence.

## 2.5 Package structure

```
cmd/research/main.go                 # flags, graph loading, provider wiring — mirrors cmd/discovery

internal/research/
├── engine.go                        # funnel orchestration + reflection loop + worker pool
├── config.go                        # Config + DefaultConfig(provider)
├── types.go                         # Dossier, EvidenceRecord, Finding, Reason, Verdict, Report, Task
├── metrics.go                       # funnel metrics
├── intake/                          # graphs → dossiers; admission filter
├── icprules/                        # RuleSet types, compiler (1 cached LLM call), matching helpers
├── planner/                         # Research Planner: typed tasks + gap planning (deterministic)
├── gather/                          # task executors: probe, website fetcher, searcher; tiers; cache
├── analyze/                         # deterministic scanners → findings
├── gates/                           # static / evidence / coverage gates
├── verdict/                         # investment-committee arbiter + citation verifier
├── confidence/                      # tier-weighted confidence calculator
├── report/                          # ResearchReport builder + graph assembly
└── memory/                          # research memory: verdicts, evidence cache index, journal, runs
```

Dependency rule: `research` imports `graph`, `business/llm`, `market/search`,
`market/evidence`, `crawler/cleaner`, `crawler/markdown`, `discovery/linkedin/types`
(planner structs), `discovery/merge` (stable IDs). It never imports discovery's engine
internals — no engine calls another engine.

## 2.6 Core types (implemented shape)

```go
type Tier int                        // 1, 2, 3 — see §2.4
type Dimension string                // identity, scale, geography, industry, business_model,
                                     // technology, pain, buying_signal
type Polarity string                 // supports | refutes | neutral
type VerdictType string              // REJECTED (zero state) | INSUFFICIENT_EVIDENCE | APPROVED

type ResearchTask struct {
    ID, Type string                  // type: fetch_website_pages | search_pricing | ...
    Objectives []Dimension
    Query, URL string                // exactly one set, depending on executor
    Reason string                    // why the planner emitted it (traces to RuleSet need)
}

type EvidenceRecord struct {
    ID, URL, Domain, Title, Snippet, Markdown string
    SourceType evidence.SourceType
    Tier       Tier
    TaskID     string                // which planned task produced it (provenance)
    RetrievedAt time.Time
    ContentHash string
}

type Finding struct {
    ID, Analyzer string
    Dimension Dimension
    Polarity  Polarity
    Statement string
    EvidenceIDs []string             // must be non-empty
}

type Reason struct {
    Code, Statement, ICPField string
    EvidenceIDs []string
}

type ResearchVerdict struct {
    CompanyID string
    Verdict   VerdictType
    DecidedBy string                 // stage/gate that decided
    Confidence int                   // Go-computed, tier-weighted
    Reasons   []Reason
    Dimensions map[Dimension]string  // aligned | misaligned | unknown
    ICPHash   string
    ResearchedAt time.Time
}

// The primary artifact. Powers dashboard, outreach, Ask-AI.
type ResearchReport struct {
    CompanyID, CompanyName string
    ExecutiveSummary string                    // committee-written for survivors,
                                               // deterministic template for early rejects
    ICPMatch  map[Dimension]DimensionAssessment
    Evidence  []EvidenceRecord                 // tiered, full provenance
    Findings  []Finding
    BuyingSignals   []CitedStatement
    NegativeSignals []CitedStatement
    Risks           []string
    OpenQuestions   []string                   // includes uncovered dimensions
    Coverage  map[Dimension]float64
    Verdict   ResearchVerdict                  // last section — derived, disposable
}
```

Seam interfaces (all replaceable/testable): `planner` is pure; `gather.Searcher`,
`gather.Fetcher`, `gather.Prober` (network seams); `analyze.Analyzer` and `gates.Gate`
(pure); `verdict.Arbiter` (the only LLM seam besides the compiler).

## 2.7 Research Memory (checkpoint + incremental)

```
.research/
├── rulesets/<icp-hash>.json        # compiled RuleSet cache
├── memory.json                     # per-company: verdict, report path, ICPHash,
│                                   #   DiscoveryFingerprint, ResearchedAt, evidence index
├── journal.jsonl                   # append-only, one line per finalized company (crash-safe)
├── evidence/<company-id>/<url-hash>.json    # cached EvidenceRecords (content-hashed, TTL)
├── reports/<company-id>.json       # full ResearchReport per company
└── runs.json                       # RunMetadata per run
```

**Skip rule** — research is served from memory iff
`DiscoveryFingerprint unchanged AND ICPHash unchanged AND age < Revisit<verdict-class>`
(rejected 30d, insufficient 7d, approved 14d). ICP change re-opens everything; a Discovery
`UPDATED` re-opens one company; `-force` overrides. Evidence pages are cached per-URL with
`EvidenceTTL` (7d) so re-research refetches only stale pages. Checkpointing is per-company
(journal line = finalized); `-resume` skips finalized IDs; a crash loses at most the
in-flight workers.

## 2.8 Concurrency

Company-level worker pool (default 5) with the existing jobs/results/index-map pattern;
decoupled resource limiters: serialized jittered search client (keyless DDG), per-domain
fetch politeness, LLM semaphore. No shared mutable state between companies; memory store is
the only synchronized structure.

## 2.9 Cost model

1 RuleSet compile per ICP hash + ≤1 committee call per company surviving all deterministic
stages + `MaxLLMCalls` hard ceiling. Uniform per-company task budget (planner) keeps network
cost flat. Token discipline: top-K tier-ranked snippets, 8000-char markdown caps. Repeat
runs cost ≈ new/changed companies only. `llm.TokenUsage` recorded per call into `runs.json`.

## 2.10 Error handling

Governing rule: **no error path may produce an approval.**
LLM failure/unparseable → `INSUFFICIENT_EVIDENCE` (raw response journaled); fetch failure →
counts against coverage (distinct from dead-site rejection); search blocked → website-only
research with correspondingly capped coverage; per-company panic recovered and journaled as
`errored`; SIGINT/crash → journal+memory already hold finalized companies, `-resume`
continues; exhausted budget → remaining companies left untouched and reported, never
silently defaulted.

## 2.11 Graph output

`research-graph.json` = Discovery Graph + evidence-first research overlay:

- `evidence` nodes for every `EvidenceRecord` (URL, snippet, tier, source type, task
  provenance, retrieved_at) — **persisted even for rejected companies**;
- `inference` nodes for `Finding`s (`SUPPORTED_BY` evidence, `CONTRADICTS` for refutations);
- new `research_report` node per company (`HAS_REPORT`) carrying the report sections;
- new `research_verdict` node per company (`HAS_VERDICT`, `DERIVED_FROM` findings);
- `MATCHES_ICP` relation only for APPROVED companies.

All nodes carry `Trace` and evidence-backed `Confidence`, satisfying `graph.Validate`.

## 2.12 Testing

Pure-function majority (gates, rules, planner, tiers, verifier, confidence) → table-driven;
determinism tests (same inputs → identical report); `llm.MockProvider` for compiler/arbiter
including malformed JSON, uncited and hallucinated citations (must fail closed); fake
`Searcher`/`Fetcher`/`Prober` fixtures for archetypes (perfect-fit SaaS, agency, dead site,
wrong geo, thin evidence); full-funnel integration with kill-and-resume assertions; real
network behind `testing.Short()`.

## 2.13 Observability

`Metrics`: admitted / memory-hits / researched; per-stage rejection counts (funnel shape =
health); reason-code histogram; approval rate; tasks executed vs cache hits; LLM calls,
tokens, cost; per-stage durations; coverage distribution. `slog` + run summary + `runs.json`.

## 2.14 Future extensibility

- New evidence sources = new task type + executor (GitHub org scanner, job boards,
  Crunchbase) — the tier model already has slots for them.
- New rejection dimensions = `Analyzer` + `Gate`, no engine changes.
- **Contact Discovery consumes the Research Graph** (approved companies + buying-committee
  ICP fields) — contacts are discovered after research, not from raw Discovery output.
- Scheduled runs: TTL-driven memory makes cron cheap; an orchestrator invokes `cmd/research`
  like every other binary.
- Ask-AI / dashboard / outreach read `ResearchReport` nodes directly.
- `INSUFFICIENT_EVIDENCE` is a human-review queue; a reviewer ruling pins a verdict in memory.
- Verdict re-derivation: because evidence is the asset, improved rules or a changed ICP can
  re-score companies from cached evidence without re-fetching.

## 2.15 Implementation phases

1. **Phase 1 — deterministic core**: types, config, tiers, intake, RuleSet evaluator, static
   gates, planner, memory, journal, cmd wiring (zero network/LLM, fully testable).
2. **Phase 2 — evidence layer**: probe, fetcher, searcher, task execution, cache, analyzers,
   evidence/coverage gates, reflection loop.
3. **Phase 3 — LLM layer**: RuleSet compiler, committee arbiter, citation verification,
   confidence, report + graph assembly.
4. **Phase 4 — hardening**: TTLs, resume tests, metrics, cost ceilings, integration fixtures.
