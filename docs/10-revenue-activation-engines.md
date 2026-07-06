# Revenue Activation Engines — Qualification, Contact Discovery, Outreach

**Status:** Implemented (2026-07-06). Covers PRD Volume 3 sections
"Qualification", "Contact Discovery", and "Outreach Platform".

These three engines complete the pipeline after the Research Engine:

```text
Research Graph + Reports
        │
        ▼
  Qualification  (cmd/qualify)     deterministic, 0 LLM calls
        │
        ▼
Contact Discovery (cmd/contacts)   1 LLM call per company, excerpt-verified
        │
        ▼
    Outreach     (cmd/outreach)    1 LLM call per contact, citation-verified,
        │                          human approval required
        ▼
 pending_approval drafts → human review → approved
```

All three follow the platform invariants: evidence-first, rejection over
selection, deterministic Go wherever an LLM is not strictly necessary, budget
caps on every LLM touchpoint, per-engine memory to never repeat work, and a
graph overlay that preserves full provenance.

---

## 1. Qualification Engine (`internal/qualify`, `cmd/qualify`)

Ranks companies that **survived research**. Purely deterministic — the inputs
(ICP match, evidence tiers, cited buying signals, coverage, verdict
confidence) were all produced and citation-verified upstream, so ranking them
requires zero LLM reasoning.

**Input:** `.research/reports/*.json` (latest report per company wins),
optionally `research-graph.json` for the overlay.

**Scoring (0–100):** weighted blend, weights sum to 1.0:

| Sub-score | Weight | Source |
|---|---|---|
| ICP fit | 0.30 | fraction of ICP dimensions assessed `aligned` (unknown counts against — rejection philosophy) |
| Buying intent | 0.25 | cited buying signals (saturates at 3), minus cited negative signals |
| Evidence quality | 0.20 | tier-weighted mean, volume-damped below 4 records |
| Verdict confidence | 0.15 | research verdict confidence |
| Coverage | 0.10 | mean gate coverage |

**Outcomes:**
- `APPROVED` → scored opportunity: tier P1 (≥75) / P2 (≥55) / P3, next action
  `contact_discovery` (P1/P2) or `human_review` (P3), with numeric reasoning lines.
- `INSUFFICIENT_EVIDENCE` → re-research queue with coverage gaps.
- `REJECTED` / `ERRORED` → counted, excluded.

**Outputs:** `.qualify/opportunities.json`; `qualified-graph.json` with
`opportunity` nodes and `HAS_OPPORTUNITY` edges. Ranking is fully
deterministic including tie-breaks (score → confidence → evidence count → ID).

---

## 2. Contact Discovery Engine (`internal/contacts`, `cmd/contacts`)

Identifies buying-committee members for opportunities cleared for contact
discovery. Evidence source is the company's **own website** (Tier 1):
homepage + team/about/leadership pages, discovered from homepage links and
well-known paths, capped by `-max-pages`.

**Pipeline per company:**
1. Fetch pages (reuses the Research Engine's `gather.Fetcher`).
2. One LLM extraction call (budget-capped by `-max-llm-calls`), temperature 0.
3. **Deterministic verification:** each extracted contact must carry a
   verbatim excerpt found in a fetched page (whitespace/case-normalized) that
   names the person. Failures are kept as rejections with reasons — never as
   contacts.
4. Influence mapping (pure Go): role title vs. the Planner ICP's
   decision-makers/champions/end-users (read-only, singular/plural tolerant),
   falling back to the PRD default decision-maker list (founder, CEO, CRO,
   CMO, VP Marketing, Head of Growth, RevOps, Product Marketing).
5. Confidence (pure Go): 70 base for verified Tier-1 excerpt, +10 role
   stated, +10 public profile cited, cap 95.

**Memory:** `.contacts/memory.json` keyed by company fingerprint
(companyID + website), TTL 30 days, `-force` to override. Repeat runs cost
zero LLM calls for unchanged companies.

**Outputs:** `.contacts/contacts.json` (+ per-company artifacts);
`contacts-graph.json` with `contact` nodes, `CONTACT_FOR` edges, and
per-contact evidence nodes (`SUPPORTED_BY`).

**Deferred:** LinkedIn people-search enrichment. The evidence model already
supports it; wiring the existing browser stack in is opt-in future work (kept
out to avoid non-consensual session usage by default).

---

## 3. Outreach Engine (`internal/outreach`, `cmd/outreach`)

Drafts personalized outreach **only for research-APPROVED companies** — the
approval guard in `PlanPairs` is absolute and tested. Never sends anything.

**Pipeline per (company, contact) pair (top-N contacts per company, default 3):**
1. One LLM call with the research executive summary, verified buying signals,
   tier-ranked evidence excerpts, the contact, and the vendor summary from the
   Planner strategy (read-only).
2. **Deterministic citation verification:** every `evidence_id` the draft
   cites must exist in the research report; invalid IDs are struck; a draft
   left with zero verified citations is rejected and journaled.
3. Draft stored as `pending_approval` in `.outreach/drafts/` — generation is
   idempotent per pair (existing drafts are skipped unless `-force`).

**Draft contents:** cold email (subject + body), LinkedIn message, follow-up
sequence, personalization notes, call talking points, verified evidence
references.

**Human approval workflow (PRD: human approval for outbound actions):**

```bash
go run ./cmd/outreach -list
go run ./cmd/outreach -approve <draft-id> -note "why"
go run ./cmd/outreach -reject  <draft-id> -note "why"
```

Reviews are final (one decision per draft) and audit-logged
(`reviewed_at`, `review_note`).

**Outputs:** `.outreach/outreach.json`, draft store, `outreach-graph.json`
with `outreach` nodes, `GENERATED_OUTREACH` (company → draft), `ADDRESSED_TO`
(draft → contact), and `SUPPORTED_BY` edges into research evidence nodes.

---

## Graph model additions (`internal/graph/types.go`)

Node types: `opportunity`, `contact`, `outreach`.
Relationships: `HAS_OPPORTUNITY`, `CONTACT_FOR`, `GENERATED_OUTREACH`,
`ADDRESSED_TO` (plus reuse of `SUPPORTED_BY` / `HAS_EVIDENCE`).

## Testing

- `internal/qualify`: scoring determinism, verdict routing, tiering/next
  actions, sub-score edge cases, report dedup by recency, graph overlay,
  artifact round-trip.
- `internal/contacts`: excerpt verification (hallucination rejection,
  whitespace/case tolerance), ICP influence mapping, page gathering, engine
  end-to-end with fake fetcher + fake LLM, memory idempotency, LLM budget
  enforcement, input resolution, graph overlay.
- `internal/outreach`: approval guard (non-APPROVED never drafted), contact
  cap, citation striking + uncited-draft rejection, engine end-to-end +
  idempotency, review audit flow (double review fails), graph overlay.

All engines were additionally smoke-tested end-to-end against a locally served
synthetic company site with real LLM calls (qualify → contacts → outreach →
approve).
