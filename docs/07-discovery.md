# Discovery Engine

# Overview

The Discovery Engine is responsible for finding companies that match the user's Ideal Customer Profile (ICP).

It is not responsible for:

- Researching companies
- Qualifying companies
- Finding contacts
- Generating messages

Its only responsibility is discovering candidate companies.

---

# Goal

Input

Lead Search Plan

↓

Output

Candidate Companies

The Discovery Engine should maximize recall while maintaining high relevance.

Quality decisions happen later during Qualification.

---

# Inputs

The Discovery Engine receives

Business Profile

+

Campaign Configuration

+

Lead Search Plan

It never talks directly to the onboarding flow.

It only consumes the generated Lead Search Plan.

---

# Discovery Pipeline

Lead Search Plan

↓

Generate Source Strategies

↓

Search Data Sources

↓

Normalize Results

↓

Merge Duplicates

↓

Validate Companies

↓

Store Candidate Companies

↓

Queue Enrichment

---

# Phase 1 — Source Strategy

The Lead Search Plan is converted into source-specific searches.

Examples

LinkedIn

Company Directories

Hiring Pages

Public Business Sources

Every source receives its own optimized strategy.

The planner never generates provider-specific queries.

The Discovery Engine does.

---

# Phase 2 — Source Search

Every source runs independently.

Example

Worker 1

↓

LinkedIn

Worker 2

↓

Company Directory

Worker 3

↓

Public Sources

Workers execute in parallel.

---

# Phase 3 — Company Parsing

Every discovered company is normalized.

Extract

- Name
- Website
- LinkedIn URL
- Description
- Industry
- Headquarters
- Employee Size

Only lightweight metadata.

No enrichment.

---

# Phase 4 — Deduplication

Multiple sources may return the same company.

Merge by

Website

↓

LinkedIn URL

↓

Normalized Company Name

One company should exist only once.

---

# Phase 5 — Validation

Reject only invalid companies.

Examples

No website

Broken profile

Invalid company

Spam

Do NOT reject because

- Wrong ICP
- Wrong industry
- Wrong company size

Qualification handles those later.

---

# Phase 6 — Queue Enrichment

Every valid company is queued.

Company

↓

Enrichment Queue

Discovery immediately continues.

Discovery never waits for enrichment.

---

# Discovery Sources

Current MVP

LinkedIn

Company Websites

Public Company Sources

Future

Crunchbase

Product Hunt

YC

G2

GitHub

Directories

Job Boards

---

# Discovery Principles

Discovery maximizes recall.

Qualification maximizes precision.

Never mix the two.

---

# Worker Architecture

Discovery Job

↓

Multiple Search Workers

↓

Merge Worker

↓

Dedup Worker

↓

Validation Worker

↓

Enrichment Queue

Every worker is independent.

---

# Company Schema

Every discovered company contains only

- Name
- Website
- LinkedIn
- Description
- Industry
- Employee Size
- Headquarters

Everything else belongs to Enrichment.

---

# Caching

Discovery caches

- Previously searched companies
- Previously processed websites
- Duplicate LinkedIn profiles

The same company should never be rediscovered during the same run.

---

# Incremental Discovery

After the first run

Future runs search only for new companies.

Previously discovered companies are skipped.

Only new companies enter the enrichment queue.

---

# Failure Recovery

If one source fails

Continue with remaining sources.

Discovery should never stop because one provider becomes unavailable.

---

# Scalability

Each source has its own worker pool.

Examples

LinkedIn Workers

Company Source Workers

Merge Workers

Dedup Workers

All scale independently.

---

# Success Metrics

A successful discovery run should

- Find relevant companies quickly
- Avoid duplicate companies
- Queue enrichment immediately
- Never block on downstream phases

The Discovery Engine finishes when every discovered company has been stored and queued for enrichment.