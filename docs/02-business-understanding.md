# Business Understanding Engine

## Purpose

The Business Understanding Engine is the foundation of the entire platform.

It transforms an unknown website into a structured Business Knowledge Graph.

The system should never rely on homepage keywords.

Instead, it should understand the complete business exactly like an experienced founder or product manager would.

Every later module consumes this graph.

Nothing downstream should read the website again unless confidence is low.

---

# Goal

Input

Website URL

Output

Business Knowledge Graph

---

# Philosophy

The objective is NOT to summarize a website.

The objective is to understand the business.

Understanding means extracting relationships instead of text.

Example

Instead of

"Payment orchestration platform"

the engine should understand

Product

↓

Solves

↓

Payment Routing

↓

Needed By

↓

International Ecommerce

↓

Buyer

↓

Engineering Team

↓

Integrates With

↓

Stripe

↓

Not Competitor

Knowledge is represented as connected entities instead of paragraphs.

---

# Crawling Strategy

The crawler should discover every important page.

Priority

Homepage

About

Pricing

Features

Customers

Case Studies

Integrations

Documentation

API

Blog

Changelog

FAQ

Terms

Privacy

Resources

Any remaining internal page

---

# Data Extraction

Every page should produce

Title

Headings

Paragraphs

Lists

Tables

Navigation

Buttons

Metadata

Schema

Images ALT text

Internal links

Footer

No reasoning.

Only extraction.

---

# Cleaning

Normalize

Markdown

Remove

Cookies

Navigation duplication

Footers

Repeated content

Scripts

Tracking

Styles

Advertisements

---

# Reasoning Phase

Once crawling completes

The AI builds a semantic understanding.

Questions

What does the company actually build?

What problem exists?

Why does this product exist?

Who experiences this problem?

Who pays?

Who owns the decision?

What value is created?

How is revenue generated?

What industries need this?

What products integrate with this?

What products compete?

What company size is targeted?

What maturity level is targeted?

---

# Knowledge Graph

The Business Understanding Engine returns a graph.

Example

Business

├── Product
│      ├── Payment Orchestration
│      ├── Multi PSP Routing
│
├── Problems Solved
│      ├── Vendor Lock-in
│      ├── Failed Payments
│      ├── Checkout Reliability
│
├── Customers
│      ├── Ecommerce
│      ├── SaaS
│      ├── Marketplaces
│
├── Buyer Personas
│      ├── CTO
│      ├── Engineering Manager
│      ├── Payments Team
│
├── Business Model
│      ├── SaaS
│
├── Pricing
│      ├── Subscription
│
├── Integrations
│      ├── Stripe
│      ├── Razorpay
│      ├── PayPal
│
├── Competitors
│      ├── Primer
│      ├── Gr4vy
│      ├── Spreedly
│
├── Features
│      ├── Smart Routing
│      ├── Retry Logic
│      ├── Analytics
│
├── Geography
│      ├── Global
│
├── Industry
│      ├── FinTech
│
└── Confidence

---

# Node Types

Every node belongs to a category.

Examples

Product

Problem

Customer

Buyer

Feature

Industry

Pricing

Business Model

Integration

Competitor

Technology

Use Case

Region

Evidence

Every node has

ID

Type

Value

Confidence

Evidence

Timestamp

Source

---

# Relationships

Relationships are more important than nodes.

Examples

Product

SOLVES

Problem

Problem

EXPERIENCED_BY

Customer

Customer

HAS_BUYER

Buyer

Product

INTEGRATES_WITH

Integration

Product

COMPETES_WITH

Competitor

Feature

SUPPORTS

Use Case

Industry

USES

Technology

Product

TARGETS

Industry

Everything should become relationships.

---

# Evidence

Every relationship must contain evidence.

Example

Stripe

Integration

Evidence

https://company.com/integrations

Confidence

99

Never create relationships without evidence.

---

# Reflection

Before returning the graph

The engine should validate itself.

Questions

Did I confuse integrations with competitors?

Did I confuse features with products?

Did I invent relationships?

Do multiple pages support this relationship?

Should additional pages be crawled?

Should documentation be revisited?

---

# Failure Rules

Unknown is acceptable.

Hallucination is not.

If evidence is insufficient

Return

Unknown

with low confidence.

Never guess.

---

# Output

The Business Understanding Engine returns

Business Knowledge Graph

The graph becomes the single source of truth for every downstream module.

Future modules are prohibited from reparsing the original website unless explicitly requested by the orchestrator.

---

# Success Criteria

A human product manager should be able to inspect the graph and completely understand

What the company builds

Who buys it

Why they buy it

What problem it solves

How it makes money

What market it serves

Without opening the original website.

If the graph satisfies this requirement, the Business Understanding Engine has succeeded.

# Non Responsibilities

The Business Understanding Engine MUST NOT

- Search Google
- Search LinkedIn
- Search Reddit
- Crawl external websites
- Perform market research
- Discover prospects
- Rank companies
- Score companies
- Generate outreach
- Predict buying intent

Its responsibility ends after understanding the business represented by the website.

---

# Internal Pipeline

The Business Understanding Engine should execute in deterministic stages.

Crawler Output

↓

Document Loader

↓

Page Ranking

↓

Evidence Extraction

↓

Entity Extraction

↓

Relationship Extraction

↓

Cross Page Reasoning

↓

Entity Resolution

↓

Business Reasoning

↓

Knowledge Graph Builder

↓

Graph Validation

↓

Business Knowledge Graph

Each stage should have a single responsibility.

Reasoning should never be mixed with graph construction.

The graph builder should be deterministic.

---

# Cross Page Reasoning

Business understanding should never be derived from a single page.

The engine must synthesize information across the entire website.

Example

Homepage

↓

"AI Search"

Pricing

↓

"Usage Based"

Documentation

↓

"Search API"

Blog

↓

"Developer Integration"

Instead of storing four disconnected facts,

the engine should conclude

↓

Search API SaaS

↓

Usage Based Business Model

↓

Developer Focused Product

Cross-page synthesis is required for accurate business understanding.

---

# Entity Resolution

Different pages may describe the same concept differently.

The engine must merge equivalent concepts into canonical entities.

Example

AI Search

Semantic Search

Web Search

Search API

Vector Search

These may all describe the same capability.

The engine should avoid duplicate nodes whenever evidence supports merging.

Every merged entity should preserve references to all supporting evidence.

---

# Confidence Model

Every node and relationship should contain a confidence score.

Confidence should be calculated using multiple signals.

Examples

- Frequency of occurrence
- Explicit language
- Page importance
- Supporting evidence
- Structured metadata
- Agreement across multiple pages

Repeated evidence should increase confidence.

Conflicting evidence should reduce confidence.

Unknown should always be preferred over hallucination.

---

# Graph Validation

Before returning the Business Knowledge Graph, validate it.

Validation Rules

- Every node must contain evidence.
- Every relationship must contain evidence.
- No orphan nodes.
- No duplicate canonical entities.
- No unsupported relationships.
- No circular business relationships unless explicitly valid.
- Every node must have confidence.
- Every relationship must have confidence.
- Every entity must have at least one source page.

If validation fails, the graph should be repaired before returning.

---

# Graph Evolution

Business understanding is not static.

When a website changes, the graph should evolve instead of being recreated.

Updated Crawl

↓

Changed Pages

↓

Re-run Reasoning

↓

Update Existing Nodes

↓

Update Existing Relationships

↓

Increment Graph Version

Historical graph versions should remain available for comparison.

---

# Versioning

Every generated Business Knowledge Graph should contain metadata.

Examples

Graph Version

Created At

Updated At

Crawler Version

Reasoning Version

Prompt Version

Model Version

This allows reproducibility, debugging and future graph migrations.

---

# Unknown Handling

Lack of evidence is acceptable.

Example

Industry

↓

Unknown

Confidence

18%

Evidence

Insufficient supporting information.

Unknown values are preferable to fabricated information.

The engine should never guess.

---

# Future Extensions

The architecture should support future expansion without redesign.

Potential future capabilities include

- Customer segmentation
- Product maturity analysis
- Competitive positioning
- Feature clustering
- Pricing evolution
- Product evolution
- Market positioning
- Historical business comparison
- Multi-language websites
- Multi-product companies

These extensions should integrate into the existing graph without changing its core architecture.

---

# Design Principles

The Business Understanding Engine should always follow these principles.

- Evidence First
- Relationships Over Text
- Graph Over Documents
- Unknown Over Hallucination
- Deterministic Graph Construction
- Modular Reasoning
- Traceable Knowledge
- Explainable Conclusions
- Extensible Architecture

Every future change should preserve these principles.

---

# Acceptance Questions

If the Business Knowledge Graph can answer all of the following questions without rereading the website, the engine has succeeded.

- What does the company build?
- What problem does it solve?
- Who experiences the problem?
- Who buys the product?
- Who makes the purchasing decision?
- What industries benefit?
- What company sizes benefit?
- What business model exists?
- How does the company generate revenue?
- What pricing strategy exists?
- What integrations exist?
- What technologies are mentioned?
- What workflows are supported?
- What use cases exist?
- What business outcomes are promised?
- What competitors are explicitly mentioned?
- What evidence supports every conclusion?

The graph should become the permanent business memory used by every downstream engine.

---

# AI Responsibilities vs System Responsibilities

The AI model is responsible for

- Understanding the business
- Extracting entities
- Inferring relationships
- Synthesizing information across pages
- Assigning confidence
- Returning structured reasoning

The system is responsible for

- Building the Business Knowledge Graph
- Deduplicating nodes
- Merging entities
- Storing graph versions
- Persisting evidence
- Graph validation
- Querying the graph

The AI should never directly construct the graph structure.

The graph builder is deterministic software.

Reasoning belongs to AI.

Knowledge storage belongs to the system.