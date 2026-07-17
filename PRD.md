# Product Requirements Document - AI Lead Generation

**Product:** AI Customer Discovery Platform (`ai-lead-generation`)
**Document type:** Consolidated PRD (single-file)
**Status:** Draft v1.0
**Last updated:** 2026-07-08
**Owner:** Product

> This document consolidates the product vision, requirements, and specification for the AI Lead Generation platform into one file. The detailed engineering spec lives in the 5-volume PRD under [`prd/`](prd/); this file is the executive-level source of truth for *what* we are building and *why*.

---

## 1. Overview

### 1.1 One-line summary

An AI platform that takes a single website URL, automatically understands the business behind it, discovers potential customers, deeply researches each one, aggressively disqualifies poor fits, and recommends only the companies that deserve the user's time - with evidence for every recommendation.

### 1.2 The core question

The platform exists to answer one question better than any existing software:

> **If you only had time to contact ten companies this week, which ten should they be, and why?**

### 1.3 Positioning

Most sales tools optimize for **more leads**. We optimize for **better decisions**. Lead quantity is a commodity; understanding *which* companies are worth contacting - and being able to justify it - is the real bottleneck we remove.

---

## 2. Problem

Modern founders and sales teams waste enormous time on manual pre-outreach research. A typical workflow to evaluate a single company today:

- Search Google, LinkedIn, Reddit
- Read the company website, hiring pages, and blog
- Check funding and news
- Identify decision makers
- Draft outreach

This is repetitive, shallow, and unscalable. The bottleneck is **not finding companies** - lists are cheap. The bottleneck is **understanding which companies are actually worth contacting**, and doing it consistently across hundreds of candidates.

### 2.1 Who has this problem

| Segment | Pain |
|---|---|
| B2B SaaS founders (pre-PMF) | No time; every wasted outreach is expensive |
| Early sales / SDR teams | Manual research doesn't scale; inconsistent qualification |
| Agencies / GTM consultants | Need repeatable, explainable targeting per client |

---

## 3. Goals & Non-Goals

### 3.1 Goals

1. Reduce user input to a **single website URL**.
2. Automate the entire path from business understanding → qualified, ranked recommendations.
3. Make **every recommendation evidence-backed and explainable**.
4. Prefer **"Unknown"** over hallucination - never invent facts.
5. Disqualify aggressively; a short list of great fits beats a long list of maybes.

### 3.2 Non-Goals (v1)

- Not a CRM. We recommend; we don't replace pipeline management.
- Not a mass-email / spam engine. Outreach is approved-only and citation-verified.
- Not a data reseller - we synthesize from public sources, we don't sell raw lists.
- No autonomous sending of outreach without human approval.

---

## 4. Product Philosophy

- User input should be minimal.
- Everything that can be automated, should be.
- Research quality > lead quantity.
- Every recommendation must be evidence-backed and explainable.
- **Unknown is better than hallucination.**
- Rejection-first: the system's default posture is skepticism.

---

## 5. Users & Personas

- **Primary - The Founder/Operator:** Provides a URL, wants a ranked shortlist with reasons, has minutes not hours.
- **Secondary - The SDR/Sales rep:** Wants consistent qualification and ready decision-maker context.
- **Tertiary - The Agency:** Runs the platform per client; needs repeatable, auditable output.

---

## 6. Solution & End-to-End Workflow

The user provides exactly one input:

```
Website URL
```

Everything else is automatic. The pipeline is a sequence of engines, each producing a knowledge graph consumed by the next.

```
Website
   │
   ▼
Business Understanding Engine ──▶ Business Knowledge Graph
   │
   ▼
Market Understanding Engine  ──▶ Market Knowledge Graph
   │
   ▼
Discovery Engine             ──▶ Candidate Company Graph
   │
   ▼
Research Engine              ──▶ Research Graph
   │
   ▼
Qualification Engine         ──▶ Qualification Graph
   │
   ▼
Contacts / Decision-Maker Engine ──▶ Decision-Maker Graph
   │
   ▼
Outreach Engine (approved-only) ──▶ Draft Graph
   │
   ▼
User Dashboard / Recommendations
```

---

## 7. Functional Requirements by Engine

### 7.1 Business Understanding Engine

**Input:** Website URL.
**Job:** Read the site and understand the business.

Extracts: Product, Business Model, Customers, Features, Integrations, Industry, Pricing, Positioning.

**Output:** Business Knowledge Graph.
**Requirements:**
- FR-1.1 Crawl and parse the primary marketing site.
- FR-1.2 Every extracted fact must cite the source page/excerpt.
- FR-1.3 Fields with no evidence are marked `Unknown`, never guessed.

### 7.2 Market Understanding Engine

**Job:** Convert business knowledge into market knowledge.

Derives: ICP, Buyer Personas, Buying Triggers, Customer Segments, Target Industries, Technology Signals, Search Opportunities, **Negative Targets** (who to exclude).

**Output:** Market Knowledge Graph.
**Requirements:**
- FR-2.1 Produce an explicit ICP definition and negative-target list.
- FR-2.2 Generate concrete, queryable search strategies for Discovery.

### 7.3 Discovery Engine

**Job:** Find candidate companies from public sources.

Sources: Google, News, company websites, hiring pages, Reddit, Product Hunt, YC directory, G2, Capterra, Hacker News.

**Output:** Candidate Company Graph.
**Requirements:**
- FR-3.1 Deduplicate candidates across sources.
- FR-3.2 Record the discovery source/provenance for each candidate.
- FR-3.3 Respect source rate limits and terms.

### 7.4 Research Engine

**Job:** Deep research on every discovered company.

Research areas: Identity, Business, Product, Market position, Signals (hiring, funding, tech), Fit indicators.

**Output:** Research Graph.
**Requirements:**
- FR-4.1 Each research claim is tied to a verifiable source excerpt.
- FR-4.2 Missing data → `Unknown`; do not infer beyond evidence.
- FR-4.3 LLM usage is budget-capped per company.

### 7.5 Qualification Engine

**Job:** Deterministic, post-research ranking and disqualification.

**Output:** Qualification Graph.
**Requirements:**
- FR-5.1 Ranking is **deterministic** (rule/score based, reproducible) with **0 LLM calls**.
- FR-5.2 Every score has a human-readable rationale referencing research evidence.
- FR-5.3 Aggressively reject poor fits with stated reasons.

### 7.6 Contacts / Decision-Maker Engine

**Job:** Find the right people to contact at qualified companies.

**Output:** Decision-Maker Graph.
**Requirements:**
- FR-6.1 Tier-1 contact discovery from company website.
- FR-6.2 Verify each contact claim against a verbatim source excerpt.
- FR-6.3 Bound LLM usage (≈1 call/company).

### 7.7 Outreach Engine

**Job:** Draft outreach for approved contacts only.

**Output:** Draft Graph (state: `pending_approval`).
**Requirements:**
- FR-7.1 Drafts generated **only** for human-approved targets.
- FR-7.2 Every claim in a draft must be citation-verified against research.
- FR-7.3 Human-in-the-loop approve/reject before anything is finalized (`-approve` / `-reject`).
- FR-7.4 The system never auto-sends.

### 7.8 Dashboard / Recommendations

**Job:** Present the ranked shortlist and the reasoning.
**Requirements:**
- FR-8.1 Show the "top N companies and why" view.
- FR-8.2 Each recommendation is drill-down explainable to source evidence.
- FR-8.3 Surface disqualified companies with reasons (auditability).

---

## 8. Cross-Cutting Requirements

### 8.1 Evidence & Trust
- Every asserted fact links to a source excerpt. Unverifiable claims are dropped or marked `Unknown`.
- LLM outputs are **deterministically verified** against source text before being persisted.

### 8.2 Cost Control
- Per-engine LLM budgets; qualification uses **zero** LLM calls.
- Caching / per-engine memory dirs to avoid recomputation.

### 8.3 Data & State
- Each engine emits a graph artifact consumed by the next stage.
- Per-engine memory directories persist intermediate state.

---

## 9. Non-Functional Requirements

| Area | Requirement |
|---|---|
| **Explainability** | 100% of recommendations traceable to source evidence |
| **Determinism** | Qualification ranking reproducible across runs |
| **Accuracy** | No hallucinated facts; `Unknown` is an acceptable output |
| **Cost** | Bounded LLM spend per company, per engine |
| **Scalability** | Hundreds of candidates per run without linear human effort |
| **Auditability** | Full trail of why each company was kept or rejected |
| **Compliance** | Public-source data only; respect source ToS and rate limits |

---

## 10. Success Metrics

| Metric | Target intent |
|---|---|
| Time-to-shortlist | From URL → ranked shortlist in minutes, not days |
| Precision of top-10 | High user-rated relevance of the top recommendations |
| Evidence coverage | % of recommendations with complete source citations (goal: 100%) |
| Disqualification rate | Healthy rejection rate (proves selectivity, not list padding) |
| Outreach acceptance | % of drafted outreach a user approves without heavy edits |
| Cost per qualified lead | Bounded and trending down |

---

## 11. Security & Compliance

- **Public sources only.** No purchasing or scraping behind auth walls that violate ToS.
- **Credential hygiene:** any session cookies or secrets (e.g. LinkedIn `li_at`) must **never** be committed. Rotate immediately if exposed in git history.
- Respect rate limits and robots directives for each discovery source.
- Human approval gate before any outreach leaves the system.

---

## 12. Scope & Roadmap

### 12.1 In scope (current)
- Business → Market → Discovery → Research → Qualification → Contacts → Outreach (draft, approval-gated).

### 12.2 Deferred / future phases
- Web dashboard + REST API surface.
- Scheduler for recurring runs.
- LinkedIn people-search inside the Contacts engine.
- Distributed queues for large-scale discovery.
- OAuth / RBAC and multi-tenant accounts.

---

## 13. Open Questions

1. What is the default value of **N** for the recommended shortlist (10?), and is it user-configurable?
2. Which discovery sources are must-have for v1 vs. fast-follow?
3. What is the per-company LLM budget ceiling, and how is it surfaced to the user?
4. How are stale research results refreshed (TTL vs. on-demand)?
5. What is the minimum evidence bar for a company to be *recommendable* vs. merely *retained*?

---

## 14. References

- Detailed engineering spec: [`prd/01-foundation.md`](prd/01-foundation.md), [`prd/02-intelligence-pipeline.md`](prd/02-intelligence-pipeline.md), [`prd/03-research-platform.md`](prd/03-research-platform.md), [`prd/04-product-platform.md`](prd/04-product-platform.md), [`prd/05-platform-engineering.md`](prd/05-platform-engineering.md)
- Product overview: [`Readme.md`](Readme.md)
- Gap analysis: [`docs/09-prd-gap-analysis.md`](docs/09-prd-gap-analysis.md)
- Revenue-activation engines: [`docs/10-revenue-activation-engines.md`](docs/10-revenue-activation-engines.md)
