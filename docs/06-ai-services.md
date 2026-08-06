# AI Services

# Overview

The platform uses multiple specialized AI services to perform reasoning tasks.

Each AI service has exactly one responsibility.

The backend owns all execution, scheduling, crawling, filtering, caching, and orchestration.

AI only performs reasoning.

---

# LLM Provider

Current Provider

OpenRouter

The backend communicates with a single LLM abstraction layer.

All AI requests pass through this layer.

The provider may be replaced in the future without changing business logic.

Current Flow

Application

↓

LLM Service

↓

OpenRouter

↓

Configured Model

---

# AI Service Architecture

Business Understanding

↓

Planning

↓

Qualification

↓

Personalization

Every service is completely independent.

No AI service calls another AI service.

---

# 1. Business Understanding

Purpose

Understand the user's business from the company website.

Runs

Once during onboarding.

Runs again only if the user refreshes the Business Profile.

Input

Website

Output

Business Profile

Responsibilities

- Understand company
- Extract description
- Extract products
- Extract services
- Extract value proposition
- Extract customer types
- Extract pain points
- Extract technologies
- Extract industry

Must NOT

- Generate search plans
- Discover leads
- Qualify companies

Output Example

Business Profile

- Company Name
- Description
- Industry
- Products
- Services
- Technologies
- Customer Types

The Business Profile is cached.

---

# 2. Planning

Purpose

Convert the Business Profile and onboarding answers into a reusable Lead Search Plan.

Runs

After onboarding is completed.

Runs again only when onboarding changes.

Input

Business Profile

+

Campaign Configuration

Output

Lead Search Plan

Responsibilities

- Understand ICP
- Prioritize industries
- Prioritize company sizes
- Prioritize buyer roles
- Prioritize buying signals
- Define exclusions
- Define competitor targets
- Define discovery strategy

Must NOT

- Search LinkedIn
- Crawl websites
- Discover companies

The generated plan is reused for every discovery run.

---

# 3. Qualification

Purpose

Evaluate whether a discovered company matches the user's ICP.

Runs

Once for every enriched company.

Input

Business Profile

Lead Search Plan

Enriched Company

Output

Decision

Confidence

Reasons

Positive Signals

Negative Signals

Responsibilities

Determine

- ICP Match
- Buying Intent
- Lead Quality
- Priority

Possible Decisions

HOT_LEAD

QUALIFIED

LOW_PRIORITY

REJECT

Must NOT

- Search websites
- Collect evidence
- Generate outreach

---

# 4. Personalization

Purpose

Generate LinkedIn outreach.

Runs

Only when the user requests it.

Never automatically.

Input

Business Profile

Qualified Company

Selected Contact

Output

LinkedIn Connection Request

Opening Message

Follow-up Drafts

Responsibilities

- Personalize message
- Reference company context
- Reference buying signals
- Reference decision maker

Must NOT

Run during discovery.

Must NOT generate messages in advance.

---

# AI Execution Rules

AI should only reason.

Backend should execute.

Examples

AI

✓ Understand business

✓ Create discovery strategy

✓ Qualify companies

✓ Generate LinkedIn messages

Backend

✓ Crawl websites

✓ Search LinkedIn

✓ Merge companies

✓ Deduplicate

✓ Schedule agents

✓ Cache results

✓ Retry failures

✓ Store data

---

# Prompt Management

Each AI service owns its own prompt.

Business Understanding Prompt

Planning Prompt

Qualification Prompt

Personalization Prompt

Prompts are versioned.

Prompt changes should not require backend code changes.

---

# Model Configuration

Every AI service loads its model from configuration.

Example

Business Understanding

↓

Configured Model

Planning

↓

Configured Model

Qualification

↓

Configured Model

Personalization

↓

Configured Model

Different services may use different models.

The backend should never assume a specific model.

---

# Failure Handling

If an AI request fails

Retry

↓

Fallback

↓

Mark task as failed

↓

Continue pipeline where possible

The entire workflow should never stop because one AI task failed.

---

# Caching

Business Understanding

Cached

Planning

Cached

Qualification

Not Cached

Personalization

Generated on demand

This minimizes cost and latency.

---

# Design Principles

- One AI service, one responsibility.
- AI reasons, backend executes.
- Every AI output is structured.
- Every AI service is independently replaceable.
- AI should never perform deterministic work.
- Expensive AI outputs should be cached whenever possible.