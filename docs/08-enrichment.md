# Enrichment Engine

# Overview

The Enrichment Engine is responsible for transforming a discovered company into a rich, structured company profile.

Discovery only finds companies.

Enrichment understands companies.

The output of Enrichment becomes the input for Qualification.

---

# Goal

Input

Candidate Company

↓

Output

Enriched Company

---

# Responsibilities

The Enrichment Engine is responsible for:

- Website validation
- Website crawling
- Metadata extraction
- Technology detection
- Product detection
- Service detection
- Buying signal extraction
- Company normalization
- Evidence collection
- Confidence scoring

It is NOT responsible for:

- ICP matching
- Qualification
- Lead scoring
- Message generation

---

# Input

Each enrichment job receives

Company Name

Website

LinkedIn URL

Basic Metadata

---

# Enrichment Pipeline

Candidate Company

↓

Liveness Check

↓

Website Crawl

↓

Content Processing

↓

AI Extraction

↓

Evidence Creation

↓

Structured Company Profile

↓

Qualification Queue

---

# Phase 1 — Website Liveness

Purpose

Determine whether the website is reachable.

Possible Results

ALIVE

UNKNOWN

DEAD

A dead website does not immediately reject the company.

The status is stored for later evaluation.

---

# Phase 2 — Website Crawl

The crawler starts from the homepage.

Priority

Homepage

↓

About

↓

Products

↓

Solutions

↓

Services

↓

Pricing

↓

Careers

↓

Contact

Maximum pages

6

Stop early if enough information has already been collected.

---

# Phase 3 — Content Processing

Raw HTML is converted into clean text.

Remove

Navigation

Footer

Cookie banners

Scripts

Duplicate text

Output

Clean Company Content

---

# Phase 4 — AI Extraction

The LLM receives

Business Profile

+

Clean Company Content

+

LinkedIn Metadata

The AI extracts structured information.

---

# Extracted Fields

Company Description

Business Model

Industry

Products

Services

Technologies

Target Customers

Company Size

Headquarters

Value Proposition

Customer Pain Points

Pricing Availability

Hiring Status

Funding Mentions

Buying Signals

Competitor Mentions

---

# Buying Signals

Examples

Hiring Engineers

Hiring Sales

Funding Announcement

New Product Launch

Expansion

Technology Migration

Partnership

Major Customer Announcement

Leadership Hiring

Acquisition

---

# Technology Detection

Examples

Shopify

Stripe

React

Next.js

AWS

Azure

Docker

Kubernetes

OpenAI

Anthropic

Supabase

Postgres

---

# Products

Extract products offered by the company.

Example

CRM

AI Chatbot

Payment Gateway

Customer Support Platform

Analytics Platform

---

# Services

Extract services.

Examples

Consulting

Implementation

Support

Managed Services

Training

---

# Evidence Collection

Every extracted field must contain evidence.

Evidence includes

Source URL

Source Type

Confidence

Timestamp

Extractor

Evidence is attached to the company profile.

---

# Confidence

Every extracted field has an independent confidence score.

Example

Industry

95%

Technologies

84%

Products

90%

Buying Signals

71%

The frontend may display confidence if required.

---

# Company Profile

Output

Company Name

Website

LinkedIn

Description

Industry

Business Model

Products

Services

Technologies

Buying Signals

Company Size

Headquarters

Evidence

Confidence

Liveness

Extraction Timestamp

---

# Queue Qualification

After enrichment completes

The company is added to the Qualification Queue.

Enrichment immediately proceeds to the next company.

It never waits for qualification.

---

# Worker Architecture

Enrichment Queue

↓

Worker

↓

Website Fetch

↓

Crawler

↓

AI Extraction

↓

Evidence Builder

↓

Save Company

↓

Qualification Queue

---

# Retry Strategy

If crawling fails

Retry

↓

Retry

↓

Retry

↓

Mark UNKNOWN

Continue pipeline.

Never stop discovery because one company failed.

---

# Caching

Cache

Website Content

AI Extraction

Technology Detection

Company Profile

Future enrichment runs reuse cached data unless the website changes.

---

# Performance Targets

Homepage fetch

< 5 seconds

Maximum crawl

< 30 seconds

Average enrichment

< 20 seconds

Parallel workers

Configurable

The enrichment engine should always process companies concurrently.

---

# Design Principles

Collect facts.

Do not make decisions.

Every extracted field must have supporting evidence.

The output should be deterministic, structured, and reusable.

Qualification is responsible for deciding whether the company is a good lead.

Enrichment is only responsible for understanding the company.

---

# Evidence-First Architecture

## Philosophy

The Enrichment Engine should not be website-first.

It should be evidence-first.

Instead of relying on a single website, the engine should combine information from multiple trusted sources before asking the LLM to reason.

This improves extraction quality, reduces hallucinations, and makes downstream qualification significantly more reliable.

---

## Traditional Approach (Not Recommended)

Website

↓

Raw HTML

↓

LLM

↓

Company Profile

Problems

- Depends entirely on one website
- Poor websites produce poor results
- Missing information reduces extraction quality
- Higher hallucination risk

---

## Evidence-First Approach (Recommended)

LinkedIn Metadata
        │
        │
Website Content
        │
        │
Public Company Signals
        │
        │
Structured Metadata
        │
        ▼
Evidence Aggregator
        │
        ▼
Structured Evidence Package
        │
        ▼
LLM Extraction
        │
        ▼
Structured Company Profile

---

## Evidence Sources

The Enrichment Engine combines evidence from multiple sources.

Examples

### LinkedIn

- Company Name
- Description
- Industry
- Employee Size
- Headquarters
- Specialties
- Website

---

### Website

- Homepage
- About
- Products
- Services
- Pricing
- Careers
- Contact

---

### Public Signals

Examples

- Hiring
- Funding
- Partnerships
- Product launches
- Press releases

---

### Discovery Metadata

Information already collected during Discovery.

Examples

- Website
- LinkedIn URL
- Company Name
- Industry
- Employee Count
- Headquarters

---

## Evidence Aggregator

Before calling the LLM, all evidence is normalized into a single structured object.

Example

{
    "linkedin": {...},
    "website": {...},
    "signals": [...],
    "metadata": {...}
}

The LLM never receives raw HTML directly.

Instead, it receives clean, structured evidence.

---

## Why This Matters

Using structured evidence instead of raw pages provides several benefits.

- Better extraction quality
- Lower hallucination rate
- Higher confidence
- More consistent outputs
- Easier debugging
- Better qualification accuracy

---

## Design Principle

The LLM should never be responsible for searching.

The backend is responsible for collecting facts.

The LLM is responsible for understanding those facts.

Backend

↓

Collect Evidence

↓

Normalize Evidence

↓

LLM

↓

Structured Knowledge

Never

Website

↓

LLM

↓

Guess Everything