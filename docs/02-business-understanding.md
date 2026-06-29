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