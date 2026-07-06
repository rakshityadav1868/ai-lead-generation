
# Volume 3 — Research, Qualification & Revenue Activation
## GTM Intelligence Platform Product Requirements Document

---

# Purpose

The Research Platform transforms discovered companies into evidence-backed opportunities.

Discovery answers:

> Who might be interesting?

Research answers:

> Should we actually spend time selling to this company?

Research is intentionally designed as a **rejection-first** system. Every company begins as an unproven hypothesis and must earn approval through verifiable evidence.

---

# High-Level Workflow

```text
Discovery Graph
      │
      ▼
Research Intake
      │
      ▼
ICP Rule Compilation
      │
      ▼
Research Planning
      │
      ▼
Evidence Gathering
      │
      ▼
Evidence Classification
      │
      ▼
Coverage Analysis
      │
      ▼
Reflection Loop
      │
      ▼
Committee Review
      │
      ▼
Research Report
      │
      ▼
Qualified Opportunities
```

---

# Research Intake

The Research Engine consumes:

- Discovery Graph
- Planner-generated ICP
- Business Graph
- Market Graph

Only structured discovery outputs are accepted. Every company carries provenance, confidence, discovery history, and planner lineage.

---

# ICP Consumption

The Planner is the single source of truth for the Ideal Customer Profile.

Research never regenerates the ICP.

Instead it compiles the planner output into a deterministic rule set used for evaluation.

Typical rule dimensions include:

- Industry
- Company size
- Geography
- Funding stage
- Technologies
- Buying committee
- Use cases
- Pain points
- Buying triggers

---

# Research Planner

The planner converts ICP requirements into deterministic research tasks.

Example task categories:

- Website validation
- Pricing
- Customers
- Technologies
- Hiring
- Founder activity
- Funding
- Integrations
- News
- Reviews

Tasks are budgeted and objective-driven.

---

# Evidence Collection

Evidence is gathered from trusted public sources.

Examples:

- Company website
- LinkedIn
- GitHub
- Documentation
- Blog
- Press
- Funding databases
- Public news
- Communities

Each evidence item records:

- Source
- URL
- Timestamp
- Confidence
- Supporting excerpt
- Objective fulfilled

---

# Evidence Tiers

Tier 1
- Official website
- LinkedIn

Tier 2
- GitHub
- Blogs
- Documentation
- Press

Tier 3
- Reviews
- Community discussions
- Aggregators
- Public forums

Tier quality influences confidence.

---

# Coverage Analysis

Research evaluates whether enough evidence exists to judge the company.

Coverage dimensions include:

- Product
- Market
- Technology
- Customer
- Hiring
- Growth
- Leadership
- Integrations
- Buying signals

Missing dimensions become research gaps.

---

# Reflection Loop

If coverage is insufficient, the engine performs one targeted reflection cycle.

It plans only the missing evidence, executes additional tasks, and re-evaluates coverage.

If evidence remains insufficient after the configured budget, the company is marked as insufficient rather than approved by guesswork.

---

# Research Memory

Persistent memory avoids repeating work.

Stores:

- Company fingerprint
- ICP hash
- Previous verdict
- Evidence cache
- Research reports
- Run history
- TTL policies

Repeated executions reuse valid research whenever possible.

---

# Committee Review

A committee-style reasoning stage evaluates only companies with sufficient evidence.

Responsibilities:

- Compare evidence against ICP
- Identify strengths
- Identify risks
- Challenge assumptions
- Require citations
- Produce explainable verdicts

Possible outcomes:

- Approved
- Rejected
- Insufficient Evidence

---

# Research Report

Every researched company produces a structured report.

Sections include:

1. Executive Summary
2. ICP Match
3. Evidence Summary
4. Buying Signals
5. Risks
6. Missing Information
7. Recommendation
8. Final Verdict

Reports become first-class platform artifacts.

---

# Qualification

Qualification ranks companies that survive research.

Signals considered:

- ICP fit
- Evidence quality
- Buying intent
- Strategic importance
- Urgency
- Confidence

Outputs:

- Priority
- Next action
- Reasoning
- Confidence

---

# Contact Discovery

Purpose:

Identify the people most likely to participate in the buying decision.

Targets include:

- Founder
- CEO
- CRO
- CMO
- VP Marketing
- Head of Growth
- RevOps
- Product Marketing

For every contact:

- Name
- Role
- Buying influence
- Confidence
- Public profile
- Contact methods
- Supporting evidence

---

# Outreach Platform

Outreach is generated only after research approval.

Inputs:

- Research Report
- Contact profile
- Buying signals
- Company context

Outputs:

- Cold email
- LinkedIn message
- Follow-up sequence
- Personalization notes
- Call talking points

Every generated message references real evidence rather than generic templates.

---

# Human Review

The platform is designed for approval workflows.

Users may:

- Review evidence
- Review reports
- Approve outreach
- Reject recommendations
- Add notes
- Trigger re-research

---

# Metrics

Research Platform metrics include:

- Approval rate
- Rejection rate
- Insufficient evidence rate
- Average evidence per company
- Cost per company
- Research duration
- Cache hit rate
- Reflection success rate

---

# Acceptance Criteria

A production-ready Research Platform should:

- Never approve without evidence.
- Preserve every citation.
- Produce deterministic reports where possible.
- Minimize repeated work through memory.
- Explain every recommendation.
- Integrate seamlessly with Contact Discovery and Outreach.

---

**End of Volume 3**

Volume 4 covers the Dashboard, User Experience, Graph Explorer, APIs, Workspace model, analytics, and product interface.
