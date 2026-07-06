# AI Customer Discovery Platform

> An AI platform that automatically understands a B2B SaaS business, discovers potential customers, deeply researches them, aggressively qualifies them, and recommends only the companies that deserve your time.

---

# Vision

Most sales tools optimize for more leads.

We optimize for better decisions.

The platform should answer one question better than any existing software.

> If you only had time to contact ten companies this week, which ten should they be, and why?

---

# The Problem

Modern founders waste countless hours researching companies.

Typical workflow today

- Search Google
- Search LinkedIn
- Search Reddit
- Read company websites
- Check hiring pages
- Read blogs
- Check funding
- Find decision makers
- Write outreach

Most of this work is repetitive.

The real bottleneck is not finding companies.

The bottleneck is understanding which companies are actually worth contacting.

---

# The Solution

The user provides exactly one thing.

```
Website URL
```

Everything else is performed automatically.

The platform

- Understands the business
- Understands the market
- Discovers companies
- Researches every company
- Rejects poor fits
- Finds decision makers
- Recommends the best opportunities

---

# Product Philosophy

The platform follows a few simple rules.

- User input should be minimal.
- Everything possible should be automated.
- Research is more valuable than lead quantity.
- Every recommendation must be evidence-backed.
- Every recommendation must be explainable.
- Unknown is better than hallucination.

---

# High-Level Architecture

```
Website
    │
    ▼
Business Understanding Engine
    │
    ▼
Business Knowledge Graph
    │
    ▼
Market Understanding Engine
    │
    ▼
Market Knowledge Graph
    │
    ▼
Discovery Engine
    │
    ▼
Candidate Company Graph
    │
    ▼
Research Engine
    │
    ▼
Research Graph
    │
    ▼
Qualification Engine
    │
    ▼
Qualification Graph
    │
    ▼
Decision Maker Engine
    │
    ▼
Decision Maker Graph
    │
    ▼
User Dashboard
```

---

# End-to-End Workflow

## 1. Business Understanding

Reads the website.

Understands

- Product
- Business Model
- Customers
- Features
- Integrations
- Industry
- Pricing
- Positioning

Produces

Business Knowledge Graph.

---

## 2. Market Understanding

Converts business knowledge into market knowledge.

Understands

- ICP
- Buyer Personas
- Buying Triggers
- Customer Segments
- Industries
- Technology Signals
- Search Opportunities
- Negative Targets

Produces

Market Knowledge Graph.

---

## 3. Discovery Engine

Discovers candidate companies from multiple public sources.

Sources include

- Google
- News
- Company Websites
- Hiring Pages
- Reddit
- Product Hunt
- YC Directory
- G2
- Capterra
- Hacker News

Produces

Candidate Company Graph.

---

## 4. Research Engine

Performs deep research on every discovered company.

Research Areas

- Identity
- Business
- Growth
- Buying Signals
- Intent
- Pain
- Technology
- Competition
- Trust
- Decision Context

Produces

Research Graph.

---

## 5. Qualification Engine

Consumes research.

Rejects weak companies.

Recommends only high-confidence opportunities.

Produces

Qualification Graph.

---

## 6. Decision Maker Engine

Finds

- Buyers
- Champions
- Influencers
- Technical Decision Makers

Produces

Decision Maker Graph.

---

# Unified Knowledge Graph

The platform does not pass JSON between modules.

Every module extends the same graph.

```
Business Graph

↓

Market Graph

↓

Candidate Company Graph

↓

Research Graph

↓

Qualification Graph

↓

Decision Maker Graph
```

Each module enriches the graph.

No module recreates information.

---

# Repository Structure

```
.
├── cmd/
│   ├── crawler/      # website crawler
│   ├── business/     # Business Understanding Engine
│   ├── market/       # Market Understanding Engine
│   ├── discovery/    # LinkedIn Discovery Engine
│   ├── research/     # Research Engine (rejection-first)
│   ├── qualify/      # Qualification Engine (post-research ranking)
│   ├── contacts/     # Contact Discovery Engine
│   └── outreach/     # Outreach Engine (draft + human approval)
├── internal/
│   ├── crawler/
│   ├── business/
│   ├── market/
│   ├── discovery/
│   ├── research/
│   ├── qualify/
│   ├── contacts/
│   ├── outreach/
│   └── graph/        # unified Knowledge Graph model
├── prd/              # canonical Product Requirements Document (5 volumes)
├── docs/             # per-engine architecture docs + PRD gap analysis
└── README.md
```

---

# Running the Pipeline

Each engine is an independent, resumable CLI. The output of one stage is the
input of the next:

```bash
go run ./cmd/crawler   -url https://yourcompany.com        # crawl session
go run ./cmd/business                                      # → business-graph.json
go run ./cmd/market                                        # → market-graph.json
go run ./cmd/discovery                                     # → discovery-graph.json (+ .discovery/ checkpoints)
go run ./cmd/research                                      # → research-graph.json (+ .research/ memory & reports)
go run ./cmd/qualify                                       # → .qualify/opportunities.json + qualified-graph.json
go run ./cmd/contacts                                      # → .contacts/contacts.json + contacts-graph.json
go run ./cmd/outreach                                      # → .outreach/ drafts (pending approval)
go run ./cmd/outreach -list                                # review queue
go run ./cmd/outreach -approve <draft-id> -note "ok"       # human approval (audit-logged)
```

API keys live in `.env` (see `.env` key names; never commit secrets).

---

# Tech Stack

Backend

- Go

Database

- PostgreSQL

Crawler

- Colly / Playwright (where needed)

LLMs

- Provider-agnostic

Knowledge Representation

- Unified Knowledge Graph

Search

- Multiple public search providers

---

# MVP Scope

The MVP focuses on one thing.

Finding high-quality B2B customer opportunities.

The MVP does not include

- CRM
- Team collaboration
- Automated sending (outreach is drafted and requires human approval)
- Campaign management
- Analytics
- Billing
- Enterprise features

---

# Documentation

Detailed architecture is available in the `/docs` directory.

Every major AI module has its own technical specification.

These documents act as the single source of truth for implementation.

---

# Engineering Principles

Every new feature must improve at least one of the following.

- Discovery Quality
- Research Quality
- Qualification Quality
- Explainability
- Automation

If it improves none of these, it should not be added to the MVP.

---

# North Star

Build a system that consistently answers:

> "Which companies deserve my attention today, and why?"

with evidence that a founder can trust.