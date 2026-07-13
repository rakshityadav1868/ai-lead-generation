# Workflow

# Overview

This document defines the complete end-to-end user workflow of the platform.

It is the single source of truth for how a user interacts with the product from signup until ongoing AI-powered lead discovery.

---

# High Level Flow

Landing Page

↓

Sign Up

↓

Website Analysis

↓

Business Understanding

↓

Onboarding

↓

Connect LinkedIn

↓

AI Planning (Background)

↓

Create Agent

↓

Initial Discovery Run

↓

Enrichment

↓

Qualification

↓

Dashboard

↓

Continuous Discovery

↓

Lead Review

↓

Generate LinkedIn Message

↓

Approve

↓

LinkedIn Conversation

---

# Phase 1 — Authentication

User creates an account.

The user enters the workspace.

No business information exists yet.

Output

Workspace Created

---

# Phase 2 — Website Analysis

The user enters their company website.

Example

https://kairo.ai

Backend immediately starts website analysis.

The user waits approximately 10–20 seconds.

The AI extracts:

- Company Name
- Description
- Industry
- Products
- Services
- Value Proposition
- Customer Types
- Technologies
- Pain Points

Output

Business Profile

The Business Profile is stored and cached.

Future runs reuse this profile until the user refreshes it.

---

# Phase 3 — AI Onboarding

The AI already understands the business.

Now it needs to understand user preferences.

The onboarding collects:

## Target Buyers

Examples

- Founder
- CTO
- VP Engineering
- Head of Sales

---

## Target Industries

Examples

- SaaS
- Fintech
- Healthcare

---

## Company Size

Examples

- 1–10
- 11–50
- 51–200
- 201–500
- Enterprise

---

## Geography

Examples

- United States
- Europe
- India

---

## Buying Signals

Examples

- Hiring
- Funding
- Product Launch
- Technology Migration
- Team Expansion

---

## Competitors

Optional

Companies to monitor.

---

## Exclusions

Examples

- Agencies
- Freelancers
- Students

---

## Goal

Examples

- Generate qualified pipeline
- Book demos
- Find companies likely to buy

Output

Campaign Configuration

---

# Phase 4 — Connect LinkedIn

The user connects LinkedIn.

Purpose

- View profiles
- Prepare outreach
- Manage conversations

No messages are sent automatically.

Output

LinkedIn Connected

---

# Phase 5 — AI Planning (Background)

Starts immediately after onboarding.

Runs while the user connects LinkedIn.

The user never waits for this.

Inputs

Business Profile

+

Campaign Configuration

Output

Lead Search Plan

The Lead Search Plan contains:

- Priority Industries
- Priority Roles
- Company Filters
- Buying Signals
- Negative Filters
- Research Priorities

This object becomes the strategy used by Discovery.

---

# Phase 6 — Create Agent

The user reviews the setup.

Clicks

Create Agent

The backend immediately:

Creates Agent

Creates First Discovery Job

Queues Background Workers

Redirects user to Dashboard

No waiting screen.

---

# Phase 7 — Initial Discovery

Runs automatically.

Discovery searches multiple sources.

Examples

- LinkedIn
- Public Company Data
- Hiring Pages
- Company Websites

Discovery only finds companies.

No qualification happens here.

Output

Candidate Companies

---

# Phase 8 — Enrichment

Every discovered company is enriched.

The enrichment collects:

- Description
- Website
- Industry
- Business Model
- Products
- Services
- Technologies
- Hiring
- Buying Signals
- Headquarters
- Company Size

Evidence is attached to every extracted field.

Output

Enriched Company

---

# Phase 9 — Qualification

The enriched company is compared against the ICP.

The qualification engine determines:

HOT LEAD

QUALIFIED

LOW PRIORITY

REJECT

Every decision includes:

Reason

Confidence

Positive Signals

Negative Signals

Output

Qualified Lead

---

# Phase 10 — Dashboard

The user is redirected here immediately after Agent creation.

The dashboard continuously updates while the discovery pipeline runs.

Widgets

- Agent Status
- Companies Found
- Qualified Leads
- Discovery Progress
- Next Scheduled Run

The user does not refresh.

Everything updates automatically.

---

# Phase 11 — Reviewing Leads

The user opens a lead.

The platform shows:

Company

Research

Signals

Decision Makers

Reason for Qualification

No message is generated yet.

---

# Phase 12 — Generate LinkedIn Message

Only after the user selects a decision maker.

The AI generates:

Connection Request

Opening Message

Follow-up Draft

Messages are generated on demand.

Nothing is pre-generated.

---

# Phase 13 — LinkedIn Conversation

After the user approves outreach.

The conversation appears inside the LinkedIn Inbox.

Features

Conversation Timeline

AI Reply Suggestions

Follow-up Reminder

Conversation Status

---

# Phase 14 — Continuous Discovery

After the first run completes.

The Agent enters Idle state.

The scheduler automatically wakes the Agent.

Example

Every 4 Hours

Every 8 Hours

Daily

Each run searches only for new opportunities.

Previously processed companies are skipped.

Only new leads are added.

---

# Agent Lifecycle

Initializing

↓

Planning

↓

Running Discovery

↓

Enrichment

↓

Qualification

↓

Idle

↓

Scheduled Run

↓

Running Discovery

↓

Idle

This loop continues until the Agent is paused or deleted.

---

# User Responsibilities

The user:

- Creates workspace
- Completes onboarding
- Connects LinkedIn
- Reviews qualified leads
- Approves outreach

Everything else is automated.

---

# AI Responsibilities

The AI:

- Understands the business
- Creates search strategy
- Discovers companies
- Enriches companies
- Qualifies companies
- Finds decision makers
- Generates LinkedIn messages on demand
- Monitors for new opportunities

---

# Success Criteria

A successful user journey means:

- Website analyzed in under 20 seconds
- Onboarding completed in under 5 minutes
- AI Planning completed before Agent creation
- First qualified leads appear within 2–3 minutes
- Agent continues discovering new opportunities automatically
- LinkedIn outreach is generated only when requested by the user