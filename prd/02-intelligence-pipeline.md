
# Volume 2 — Intelligence Pipeline
## GTM Intelligence Platform Product Requirements Document

> This volume defines the complete intelligence pipeline responsible for transforming a business into a continuously improving stream of high-quality opportunities.

---

# Pipeline Overview

```text
Business Engine
      │
      ▼
Market Engine
      │
      ▼
Discovery Engine
```

The Intelligence Pipeline is responsible for building understanding before any downstream research begins.

---

# Part I — Business Engine

## Purpose

The Business Engine builds a structured understanding of the customer.

The output is the **Business Graph**, which becomes the canonical representation of the company.

The Business Engine should never optimize for extracting text. It should optimize for extracting knowledge.

---

## Inputs

- Root Website
- Public documentation
- Product pages
- Pricing pages
- Blog
- Careers
- Integrations
- About pages
- API documentation
- Terms and Privacy pages (optional)

---

## Pipeline

```text
Website
   │
Crawler
   │
Content Ranking
   │
Page Selection
   │
Extractor Pipeline
   │
Reasoning Engine
   │
Business Graph
```

---

## Crawl Stage

Responsibilities:

- Respect robots.txt where appropriate
- Canonical URL normalization
- Duplicate removal
- Incremental crawling
- Checkpointing
- Asset filtering
- Retry strategy

Outputs:

- Crawled pages
- Crawl metadata
- URL graph

---

## Page Ranking

The crawler may collect hundreds of pages.

Ranking determines which pages provide the highest business value.

Ranking signals include:

- Product relevance
- Feature density
- Pricing information
- Technology mentions
- Customer evidence
- Documentation richness

---

## Extractor Layer

Independent extractors execute in parallel.

Examples:

- Identity
- Products
- Features
- Pricing
- Customers
- Personas
- Competitors
- Technologies
- Integrations
- Business Model
- Use Cases

Each extractor has:

- Purpose
- Prompt
- Output schema
- Confidence
- Validation

---

## Reasoning Layer

Combines extractor outputs into a unified understanding.

Responsibilities:

- Resolve conflicts
- Merge duplicate entities
- Infer relationships
- Build graph

---

## Business Graph

Contains nodes such as:

- Company
- Product
- Feature
- Technology
- Integration
- Customer
- Persona
- Competitor
- Pricing
- Industry

Relationships capture semantic meaning rather than document structure.

---

# Part II — Market Engine

## Purpose

Understand the ecosystem surrounding the business.

The Market Engine answers:

- Who buys?
- Why do they buy?
- What triggers purchases?
- Which alternatives exist?
- Which industries are attractive?

---

## Inputs

- Business Graph

---

## Workflow

```text
Business Graph
      │
Research Planning
      │
Evidence Collection
      │
Market Reasoning
      │
Market Graph
```

---

## Research

The engine gathers external evidence including:

- Industry reports
- Public documentation
- News
- Communities
- Technology ecosystems
- Hiring trends
- Competitor positioning

---

## Outputs

Market Graph includes:

- Market Categories
- Buying Signals
- Pain Signals
- Competitors
- Alternatives
- Technologies
- Industries
- Company Sizes
- Decision Makers
- Opportunity Spaces

---

# Part III — Discovery Engine

## Purpose

Transform business understanding into discoverable companies.

Discovery maximizes recall.

Research later maximizes precision.

---

## Discovery Workflow

```text
Business Graph
        │
Market Graph
        │
Planner
        │
ICP Generation
        │
Query Expansion
        │
Search Coverage
        │
LinkedIn Search
        │
Collection
        │
Parser
        │
Merge
        │
Evidence Aggregation
        │
Adaptive Discovery
        │
Qualification
        │
Incremental Discovery
        │
Discovery Graph
```

---

## Planner

Responsibilities:

- Understand Business Graph
- Understand Market Graph
- Generate search strategies
- Produce canonical ICP
- Generate company queries
- Generate post queries
- Assign priorities
- Produce confidence scores

The Planner is the only component allowed to generate the ICP.

---

## ICP

The Planner creates:

- Primary ICP
- Secondary ICP
- Expansion ICP
- Industries
- Company Sizes
- Technologies
- Buying Committee
- Geographies
- Funding Stages

The ICP is consumed read-only by downstream engines.

---

## Query Expansion

Transforms planner intent into broad but controlled search coverage.

Responsibilities:

- Semantic expansion
- Synonyms
- Technology variants
- Role expansion
- Deduplication
- Confidence
- Diversity

---

## Search Coverage

Optimizes discovery budget.

Responsibilities:

- Query prioritization
- Page allocation
- Duplicate tracking
- Early stopping
- Coverage metrics
- Adaptive budgets

---

## LinkedIn Discovery

Primary discovery source.

Discovers:

- Companies
- Hiring
- Founder posts
- Employee posts
- Technology mentions
- Buying signals

---

## Collection

Stores immutable raw pages.

Every page records:

- URL
- Query
- Timestamp
- Source
- Metadata

---

## Parser

Converts raw pages into structured Candidate Companies.

Extracts:

- Name
- Website
- Industry
- Employee Count
- Description
- Headquarters
- Company Type
- Founded
- Specialties
- Posts

---

## Merge Engine

Combines duplicate discoveries.

Responsibilities:

- Entity resolution
- Provenance
- Discovery history
- Evidence aggregation
- Confidence calculation

---

## Adaptive Discovery

Evaluates current discovery coverage.

Generates new searches only for uncovered opportunity spaces.

Stops automatically when additional discovery value becomes insignificant.

---

## Qualification

Lightweight filtering.

Purpose:

Remove obviously poor candidates before expensive downstream research.

---

## Incremental Discovery

Maintains long-term memory.

Tracks:

- Fingerprints
- Discovery history
- Updates
- Last Seen
- Discovery Count

Only changed companies require downstream work.

---

## Discovery Graph

Canonical output.

Each company contains:

- Metadata
- Planner lineage
- Query lineage
- Evidence
- Confidence
- Signals
- Discovery history
- Qualification

The Discovery Graph becomes the only input to the Research Engine.

---

# Acceptance Criteria

- Business understanding is complete and explainable.
- Market understanding is evidence-backed.
- Discovery is reproducible.
- Every company preserves provenance.
- Every downstream engine receives structured, normalized data.

**End of Volume 2**

Volume 3 covers the Research Engine, Qualification, Contact Discovery, and Outreach Platform.
