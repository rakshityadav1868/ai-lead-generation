# Qualification Engine

## Purpose

The Qualification Engine is the decision-making system of the platform.

It consumes the Unified Knowledge Graph and determines whether a discovered company deserves the founder's time.

The Qualification Engine never performs research.

The Qualification Engine never crawls websites.

The Qualification Engine only reasons over verified evidence.

Its objective is precision.

Every recommendation must be explainable.

---

# Goal

Input

Research Graph

Output

Qualification Graph

---

# Philosophy

Finding companies is easy.

Rejecting companies intelligently is difficult.

The Qualification Engine should reject the overwhelming majority of discovered companies.

A recommendation should be extremely difficult to earn.

The engine should optimize for

Quality

Confidence

Evidence

Explainability

rather than

Lead Quantity

---

# Qualification Pipeline

Research Graph

↓

Positive Signal Analysis

↓

Negative Signal Analysis

↓

Business Fit Analysis

↓

Timing Analysis

↓

Buying Readiness Analysis

↓

Risk Analysis

↓

Confidence Calculation

↓

Qualification Graph

---

# Positive Signal Analysis

Identify evidence that increases buying probability.

Examples

Strong ICP Match

Recent Hiring

Funding

Expansion

Growing Engineering Team

Enterprise Launch

Public API

Developer Documentation

Active Product Development

Open Integrations

Recent Product Releases

Customer Growth

International Expansion

Operational Complexity

Each signal should include

Description

Impact

Evidence

Confidence

Weight

---

# Negative Signal Analysis

Identify evidence that decreases buying probability.

Examples

Inactive Product

Dead Website

No Pricing

No Product Updates

Very Small Team

No Public Activity

No Customer Evidence

No Technical Team

Wrong Industry

Wrong Geography

Wrong Business Model

Consultancy

Agency

Educational Institution

Personal Website

Open Source Project

Each negative signal should reduce confidence.

---

# Business Fit Analysis

Measure how closely the company matches the generated ICP.

Evaluate

Industry

Company Size

Business Model

Technology

Region

Operational Complexity

Growth Stage

Use Cases

Product Maturity

Customer Type

Every dimension should receive an individual score.

---

# Timing Analysis

Determine whether now is the correct time.

Look for

Funding

Hiring

Expansion

Migration

Technology Changes

Scaling

Compliance

Infrastructure Growth

Product Launches

New Markets

The engine should understand

Not only

Who

But

Why now.

---

# Buying Readiness Analysis

Estimate purchasing readiness.

Factors

Pain Severity

Operational Complexity

Technology Fit

Business Fit

Growth

Timing

Buying Signals

Intent

Trust

Business Priority

Buying readiness should never be guessed.

Only inferred through evidence.

---

# Risk Analysis

Estimate

Risk of Outreach

Potential False Positive

Missing Information

Conflicting Evidence

Weak Confidence

Data Freshness

Research Coverage

High risk companies should be rejected.

---

# Confidence Engine

Confidence is calculated using evidence.

Confidence is never generated directly by an LLM.

Every relationship contributes independently.

Example

Business Fit

Buying Signals

Pain

Intent

Growth

Trust

Risk

↓

Qualification Confidence

Every contribution should remain explainable.

---

# Recommendation Categories

Every company belongs to one category.

Reject

Monitor

Research Again

Qualified

High Priority

Only High Priority companies proceed automatically.

---

# Rejection Engine

Every rejection must contain

Reason

Evidence

Confidence

Examples

Wrong Customer Segment

Low Operational Complexity

No Buying Signals

Poor Technology Fit

No Market Activity

Very Low Confidence

Timing Not Suitable

Companies should never disappear silently.

Every rejection should be explainable.

---

# Qualification Graph

The engine extends the Unified Knowledge Graph.

Company

├── Qualification Score

├── Positive Signals

├── Negative Signals

├── Business Fit

├── Timing

├── Buying Readiness

├── Risk

├── Recommendation

└── Confidence

Every node should reference evidence.

---

# Explainability

Every recommendation should answer

Why was this company selected?

Why was it rejected?

Which evidence mattered most?

Which evidence reduced confidence?

What should change before this company becomes qualified?

No recommendation should exist without explanation.

---

# Continuous Learning

The engine should improve over time.

If founders repeatedly reject recommended companies

Qualification weights should be adjusted.

If founders repeatedly contact companies with specific characteristics

Those characteristics should receive greater importance.

Learning should always be based on user behaviour.

Never modify business rules without evidence.

---

# Reflection

Before returning results

Ask

Did I overvalue one signal?

Did I ignore conflicting evidence?

Is confidence justified?

Should more research be requested?

Would a human researcher agree with this decision?

If confidence is insufficient

Return

Research Again

instead of

Qualified.

---

# Failure Rules

Never qualify using assumptions.

Never qualify using one signal.

Never recommend because of hype.

Never optimize for lead volume.

Never hide uncertainty.

Unknown is better than incorrect.

---

# Output

The Qualification Engine returns a Qualification Graph.

Every company now contains

Recommendation

Confidence

Evidence

Positive Signals

Negative Signals

Business Fit

Timing

Buying Readiness

Risk

Only qualified companies continue to the Decision Maker Engine.

---

# Success Criteria

Given a Research Graph,

the Qualification Engine should identify the few companies that deserve immediate attention while rejecting the majority of low-value opportunities.

A founder should trust the recommendation without needing to manually repeat the research.

The system succeeds when users consistently believe

"These are exactly the companies I would have chosen after hours of manual research."