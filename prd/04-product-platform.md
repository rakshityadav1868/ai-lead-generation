
# Volume 4 — Product Platform, Dashboard & User Experience
## GTM Intelligence Platform Product Requirements Document

---

# Purpose

The Dashboard is the operating system for GTM teams.

It is not merely a reporting interface. It is the primary workspace where users understand their business, inspect AI reasoning, review opportunities, collaborate with teammates, and launch outreach.

Every screen should answer one question:

**"What should I do next, and why?"**

---

# Product Information Architecture

```text
Workspace
│
├── Home
├── Business
├── Market
├── Discovery
├── Research
├── Opportunities
├── Contacts
├── Outreach
├── Graph Explorer
├── Analytics
├── Projects
├── Notifications
├── AI Copilot
└── Settings
```

---

# Home Dashboard

Purpose:

Provide a real-time summary of the workspace.

Widgets include:

- Pipeline Health
- Companies Discovered
- Companies Approved
- Research Queue
- Contacts Found
- Outreach Drafts
- Cost
- Token Usage
- Browser Usage
- Recent Activity

---

# Business View

Displays the Business Graph.

Sections:

- Executive Summary
- Company Identity
- Products
- Features
- Pricing
- Personas
- Competitors
- Technologies
- Integrations
- Confidence Timeline

Users can inspect every extracted entity and its supporting evidence.

---

# Market View

Displays Market Graph.

Contains:

- Industry Landscape
- Buying Triggers
- Pain Signals
- Competitors
- Opportunity Map
- ICP Summary
- Market Trends

---

# Discovery Workspace

Purpose:

Monitor the discovery pipeline.

Views:

- Planner
- Query Expansion
- Search Coverage
- LinkedIn Results
- Candidate Companies
- Merge History
- Adaptive Iterations
- Incremental Updates

Filters:

- Industry
- Company Size
- Geography
- Technology
- Confidence
- Discovery Source

---

# Company Profile

Every discovered company has a dedicated page.

Sections:

1. Overview
2. Company Metadata
3. Website
4. LinkedIn
5. Technologies
6. Hiring
7. Signals
8. Discovery Timeline
9. Evidence
10. Confidence
11. Qualification
12. Research Status
13. Contacts
14. Outreach

---

# Research Workspace

Displays complete Research Reports.

Tabs:

- Executive Summary
- ICP Match
- Evidence
- Risks
- Buying Signals
- Negative Signals
- Coverage
- Committee Verdict
- Report History

Users should never need to leave this page to understand why the AI reached a decision.

---

# Opportunity Pipeline

A Kanban-style workflow.

Columns:

- Newly Discovered
- Research Pending
- Approved
- Contact Discovery
- Outreach Ready
- Contacted
- Active Conversation
- Won
- Lost

Every transition preserves history.

---

# Contact Workspace

Displays buying committee information.

Includes:

- Contact Cards
- Roles
- Confidence
- Relationship Mapping
- Social Profiles
- Email Verification
- Source Evidence

---

# Outreach Workspace

Purpose:

Manage AI-assisted outreach.

Displays:

- Draft Emails
- LinkedIn Messages
- Sequences
- Personalization
- Evidence References
- Approval Status

Every generated message links directly back to supporting evidence.

---

# Graph Explorer

Interactive visualization of the platform knowledge graph.

Users can navigate:

Business
↓

Market

↓

Discovery

↓

Research

↓

Contacts

↓

Outreach

Supports:

- Zoom
- Filtering
- Search
- Relationship highlighting
- Timeline playback

---

# AI Copilot

An AI assistant capable of answering questions about the workspace.

Example questions:

- Why was this company approved?
- Which ICP dimension failed?
- Show fintech companies using HubSpot.
- Which discoveries came from hiring signals?
- Summarize today's discoveries.

Responses should reference graph nodes and evidence.

---

# Search

Global semantic search.

Searches:

- Companies
- Contacts
- Technologies
- Industries
- Reports
- Signals
- Evidence
- Queries

---

# Analytics

Displays platform metrics.

Examples:

- Discovery Coverage
- Approval Rate
- Research Precision
- Cost Per Company
- Average Research Time
- Search Effectiveness
- ICP Coverage
- Outreach Performance

---

# Workspace Model

A workspace contains:

- Organization
- Projects
- Business Graphs
- Market Graphs
- Discovery Graphs
- Research Graphs
- Contacts
- Outreach
- Team Members

Multiple projects can coexist inside one workspace.

---

# Collaboration

Users can:

- Comment
- Assign companies
- Request re-research
- Approve outreach
- Reject outreach
- Mention teammates
- Review AI reasoning

---

# Notifications

Examples:

- Discovery complete
- Research complete
- New buying signal detected
- New contact discovered
- Outreach awaiting approval

---

# API Platform

Public REST API exposes:

- Business
- Market
- Discovery
- Research
- Contacts
- Outreach
- Reports
- Graph

Supports API keys and webhooks.

---

# CLI

The CLI mirrors every major engine.

Commands:

- business
- market
- discovery
- research
- contacts
- outreach

All commands support checkpointing and resumable execution.

---

# SDK

Official SDK responsibilities:

- Authentication
- Engine execution
- Graph retrieval
- Search
- Reports
- Contacts
- Streaming events

---

# Design Principles

- Evidence before opinion
- One source of truth
- Explainability everywhere
- Fast navigation
- Keyboard-first workflow
- Progressive disclosure
- Human approval for outbound actions

---

# Acceptance Criteria

The product interface should enable users to move from understanding their own business to sending evidence-backed outreach without leaving the platform.

Every recommendation, report, and generated message must remain traceable to its underlying evidence.

---

**End of Volume 4**

Volume 5 covers platform engineering, graph model, APIs, workers, scheduling, observability, security, deployment, and future roadmap.
