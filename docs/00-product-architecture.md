# AI Customer Discovery Platform
## Product Architecture Specification (MVP)

---

# Vision

Build the world's best AI-powered customer discovery platform for B2B SaaS.

The platform should require only one input from the user:

```
Website URL
```

Everything else must happen automatically.

The user should never manually:

- Define ICP
- Enter keywords
- Select industries
- Configure search queries
- Create filters
- Define buying signals

Every decision should be made by the AI.

---

# Product Philosophy

The goal of this product is NOT to generate more leads.

The goal is to recommend the highest quality companies that deserve the founder's limited time.

Instead of producing thousands of leads, the system should aggressively reject poor-fit companies and surface only companies with strong evidence that they are likely to become customers.

Quality is always more important than quantity.

---

# Core Principles

## Principle 1

User input should be minimal.

Input:

Website

Nothing else.

---

## Principle 2

Everything should be AI-driven.

The system should automatically:

- Understand the business
- Understand the market
- Build ICP
- Generate search strategy
- Discover companies
- Research companies
- Reject weak companies
- Find decision makers
- Generate outreach

No manual work.

---

## Principle 3

Research before outreach.

The platform should never generate outreach before fully understanding the company.

Research quality is the product.

Outreach is only the final output.

---

## Principle 4

Evidence over assumptions.

Every recommendation must be backed by public evidence.

Never recommend a company because "AI thinks so."

Recommend companies because evidence supports the recommendation.

---

## Principle 5

Reject more than recommend.

The platform should reject the vast majority of discovered companies.

Example

Discovered

1000 companies

Rejected

960

Recommended

40

This is expected.

---

# Workflow

User Website

↓

Business Understanding

↓

Market Understanding

↓

Discovery Engine

↓

Candidate Companies

↓

Research Engine

↓

Qualification Engine

↓

Decision Maker Engine

↓

Outreach Engine

---

# Business Understanding

The AI reads the company website.

It should understand

- Product
- Industry
- Pricing
- Customers
- Business model
- Integrations
- Features
- Positioning
- Use cases

Output

Business Intelligence

---

# Market Understanding

The AI transforms business knowledge into market knowledge.

It should understand

Who buys

Who experiences the problem

Who owns the problem

Buying triggers

Customer segments

Industries

Negative targets

Integrations

Competitors

Search opportunities

This stage creates the search strategy.

---

# Discovery Engine

Goal

Discover candidate companies.

The discovery engine should maximize recall.

It should discover as many potentially relevant companies as possible.

It should not qualify companies.

It should not generate outreach.

It should only discover.

Sources

Google

News

Hiring Pages

Company Websites

Reddit

Product Hunt

YC Companies

G2

Capterra

Hacker News

GitHub

Public directories

Search APIs

Output

Candidate Companies

---

# Research Engine

Goal

Understand every discovered company.

The Research Engine is the core IP of the product.

Every candidate company should go through multiple research stages.

Examples

Identity

Business

Growth

Buying Signals

Intent

Pain Points

Technology

Competition

Trust

Decision Makers

Every stage should return

Facts

Evidence

Confidence

Never opinions.

---

# Qualification Engine

This is the decision engine.

It should consume all research.

Apply

Rules

Weights

Positive signals

Negative signals

Evidence

Confidence

Output

Reject

or

Recommend

No hallucinations.

---

# Decision Maker Engine

Only after qualification.

Research

Founder

CEO

VP Sales

RevOps

Marketing

Decision authority

Recent activity

Public information

Best contact

---

# Outreach Engine

Uses

Business understanding

Research

Pain

Buying signals

Decision maker

Timing

To generate

Email

LinkedIn

Follow-up

Never generic templates.

Always evidence-backed personalization.

---

# Product Differentiation

Traditional tools

Generate leads.

This platform

Generates confidence.

Traditional tools

Search companies.

This platform

Researches companies.

Traditional tools

Focus on volume.

This platform

Focuses on qualification.

Traditional tools

Generate outreach.

This platform

Explains why outreach should happen.

---

# Validation Summary

User interviews consistently revealed the following pain points.

Finding companies is not the hardest problem.

Finding the right companies is.

Research takes too much time.

Founders manually switch between multiple tabs.

Most lead lists become stale quickly.

Qualification matters more than lead quantity.

Timing matters.

Public buying signals matter.

Intent matters.

Users prefer ten excellent companies over one thousand average leads.

Users want explainable recommendations.

Users care about why a company was selected.

Users also care about why companies were rejected.

These findings shape every design decision in this architecture.

---

# North Star

The platform should answer one question better than any existing software.

"If you only had time to contact ten companies this week, which ten should they be, and why?"