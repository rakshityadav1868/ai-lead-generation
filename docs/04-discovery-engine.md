# Discovery Engine

## Purpose

The Discovery Engine is responsible for finding potential customer companies.

Its objective is to maximize recall while maintaining relevance.

It does not determine whether a company is good or bad.

It does not qualify.

It does not recommend.

It simply discovers.

The Research Engine is responsible for deciding whether a discovered company deserves attention.

---

# Goal

Input

Market Knowledge Graph

Output

Candidate Company Graph

---

# Philosophy

Discovery should never rely on static lead databases.

Discovery should never rely on a single provider.

Discovery should continuously search the public internet using multiple independent sources.

Every discovered company should exist because evidence suggested it may be relevant.

Not because it appeared in a database.

---

# Discovery Pipeline

Market Knowledge Graph

↓

Search Strategy Generation

↓

Query Expansion

↓

Multi Source Discovery

↓

Entity Extraction

↓

Company Resolution

↓

Deduplication

↓

Initial Filtering

↓

Candidate Company Graph

---

# Search Strategy Generation

The Discovery Engine consumes the Market Knowledge Graph.

It never receives keywords.

Instead it receives

Problems

Industries

Customer Segments

Buyer Personas

Buying Triggers

Technology Signals

Business Signals

Negative Targets

Search Opportunities

The engine converts these into semantic search strategies.

---

# Query Expansion

Every search intent should generate multiple search variations.

Example

Intent

Companies expanding internationally

Expanded Queries

Companies expanding into Europe

Companies hiring localization teams

Companies opening international offices

Companies adding international payments

Companies launching in new markets

Companies supporting multiple currencies

The objective is to maximize discovery coverage.

---

# Discovery Sources

The engine searches multiple independent public sources.

Each source contributes different evidence.

Primary Sources

Google Search

Company Websites

News Articles

Press Releases

Company Blogs

Hiring Pages

Career Pages

Secondary Sources

Reddit

Product Hunt

YC Directory

G2 Categories

Capterra Categories

GitHub Organizations

Hacker News

Public Directories

Open Startup Directories

Technology Directories

Every source receives its own collector.

Collectors operate independently.

---

# Source Collectors

Each collector should

Search

Extract

Normalize

Return structured results

Collectors never perform reasoning.

Collectors only collect.

Example

Google Collector

↓

Search

↓

Extract URLs

↓

Extract Company Names

↓

Extract Website

↓

Return

The same principle applies to every source.

---

# Entity Extraction

Every discovered page should be analyzed.

Extract

Company Name

Website

Industry

Country

Mention Context

Discovery Source

Evidence

Confidence

If multiple companies appear on a page

Extract all.

---

# Company Resolution

Different sources may describe the same company.

Example

OpenAI

Open AI

openai.com

OpenAI Inc.

These should become one company entity.

Resolution should consider

Domain

Company Name

Aliases

Social Links

Organization Metadata

---

# Deduplication

Every company should exist only once.

Merge

Names

Domains

Discovery Sources

Evidence

Metadata

Confidence

The graph should maintain every discovery source.

Never lose evidence.

---

# Initial Filtering

This stage removes obvious noise.

Reject

Personal Websites

Portfolio Sites

Government Sites

Educational Sites

Open Source Projects

Documentation Websites

Template Websites

Spam

Dead Websites

Domains with no business activity

This is not qualification.

This is cleanup.

---

# Candidate Company Graph

Each company becomes a node.

Every node stores

Company Name

Website

Industry

Discovery Sources

Discovery Timestamp

Supporting Evidence

Confidence

The graph intentionally contains minimal information.

Deep research happens later.

---

# Continuous Discovery

Discovery should never stop.

The engine periodically searches again.

New companies

New evidence

New search opportunities

New buying signals

Existing companies should be updated instead of duplicated.

---

# Search Diversity

No single source should dominate discovery.

The engine should encourage diversity.

If Google produces 90% of companies

Increase exploration of

News

Reddit

Hiring

Communities

The objective is broad coverage.

---

# Search Feedback Loop

Research results should improve Discovery.

Example

If the Research Engine consistently rejects companies from one query

Reduce its priority.

If a query repeatedly discovers qualified companies

Increase its priority.

Discovery should continuously learn.

---

# Reflection

Before returning results

Ask

Did I search enough independent sources?

Did I overfit to one query?

Did I overfit to one website?

Did I discover enough diversity?

Did I accidentally include competitors?

Did I accidentally include integrations?

Should another search iteration run?

If confidence is low

Run another discovery cycle.

---

# Failure Rules

Never invent companies.

Never generate fictional organizations.

Never depend on one provider.

Never stop after one search.

Never optimize for quantity alone.

---

# Output

The Discovery Engine returns a Candidate Company Graph.

Every company becomes a node connected to

Discovery Sources

Evidence

Search Intent

Supporting Relationships

This graph is passed directly to the Research Engine.

---

# Success Criteria

Given only a website,

the Discovery Engine should autonomously discover hundreds of potentially relevant companies from diverse public sources.

The quality of discovery is measured by how many companies survive the Research and Qualification Engines, not by the total number discovered.

Discovery is successful when it consistently feeds high-potential candidates into the Research Engine while minimizing obvious noise.