# Market Understanding Engine

## Purpose

The Market Understanding Engine transforms the Business Knowledge Graph into a Market Knowledge Graph.

The Business Understanding Engine answers

"What does this company build?"

The Market Understanding Engine answers

"Who needs this product and under what circumstances?"

Its purpose is not to find companies.

Its purpose is to understand the market deeply enough that Discovery can search intelligently.

The user never provides an ICP.

The AI creates it automatically.

---

# Goal

Input

Business Knowledge Graph

Output

Market Knowledge Graph

---

# Philosophy

Discovery should never rely on keywords.

Discovery should rely on market understanding.

The engine must think like an experienced founder, consultant and sales strategist.

It should understand

Who buys

Why they buy

When they buy

Who should never buy

What business events trigger demand

What industries experience this problem

What technologies indicate a good fit

What company characteristics increase buying probability

---

# Responsibilities

The engine should infer

Target Market

Ideal Customer Profile

Customer Segments

Buyer Personas

Buying Triggers

Pain Triggers

Business Triggers

Growth Triggers

Negative Targets

Market Opportunities

Expansion Opportunities

Technology Signals

Industry Signals

Search Opportunities

---

# Market Knowledge Graph

The output is a graph extending the Business Knowledge Graph.

Example

Market

├── Target Markets
│      ├── Ecommerce
│      ├── SaaS
│      ├── Marketplaces
│
├── Customer Segments
│      ├── SMB
│      ├── Mid Market
│      ├── Enterprise
│
├── Buyer Personas
│      ├── CTO
│      ├── VP Engineering
│      ├── Head of Payments
│
├── Business Triggers
│      ├── International Expansion
│      ├── Payment Failure Increase
│      ├── Multi PSP Adoption
│
├── Pain Triggers
│      ├── Vendor Lock-in
│      ├── Checkout Failure
│      ├── Low Authorization Rate
│
├── Technology Signals
│      ├── Stripe
│      ├── Adyen
│      ├── Shopify
│
├── Industry Signals
│      ├── FinTech
│      ├── Ecommerce
│
├── Negative Targets
│      ├── Banks
│      ├── PSPs
│
└── Confidence

---

# Customer Understanding

The AI should identify

Who experiences the problem

Who owns the budget

Who influences the purchase

Who signs the contract

Who will use the product daily

These are different people.

Store them separately.

---

# Ideal Customer Profile Generation

Generate an ICP automatically.

Include

Industry

Company Size

Employee Range

Revenue Range

Business Model

Technology

Region

Growth Stage

Operational Complexity

Pain Level

Buying Readiness

Confidence

The user should never configure this manually.

---

# Market Segmentation

Every business serves multiple markets.

Separate them.

Primary Market

Secondary Markets

Emerging Markets

Low Fit Markets

High Value Markets

Every segment should receive an estimated confidence.

---

# Buying Trigger Detection

Determine events that increase buying probability.

Examples

Funding

Hiring

International Expansion

Product Launch

Pricing Changes

Migration

Acquisition

Compliance Changes

New Market Entry

Technology Migration

Infrastructure Scaling

Each trigger should contain

Description

Reason

Expected Impact

Confidence

Evidence Requirements

---

# Pain Trigger Detection

Identify situations where the product becomes valuable.

Examples

Operational Complexity

Growing Team

Payment Failure

Manual Workflow

Vendor Lock-in

Scaling Problems

Compliance Burden

High Infrastructure Cost

Every pain should explain

Why it exists

Who experiences it

How severe it is

---

# Technology Signals

Infer technologies that strongly correlate with potential demand.

Examples

Stripe

HubSpot

Salesforce

AWS

Azure

Shopify

Kubernetes

Postgres

Snowflake

Technology should never automatically qualify a company.

It only strengthens evidence.

---

# Positive Signals

Examples

Growing Team

Active Hiring

Enterprise Features

Developer Documentation

Public API

Open Integrations

Case Studies

Pricing Transparency

Customer Logos

Recent Releases

Healthy Product Velocity

---

# Negative Signals

Examples

Inactive Website

No Pricing

No Updates

No Customer Evidence

Very Small Team

Abandoned Product

Outdated Technology

No Public Presence

Low Product Activity

Dead Blog

Negative signals decrease qualification confidence.

---

# Search Intent Generation

This module never searches.

Instead it creates search intentions.

Examples

Companies expanding internationally

Companies hiring payment engineers

Companies integrating multiple payment providers

Companies rebuilding checkout systems

Companies migrating payment infrastructure

Companies scaling globally

The Discovery Engine consumes these intents.

---

# Search Constraints

The engine should also generate exclusions.

Examples

Do not search

Banks

Payment Gateways

Consultancies

Agencies

Individual Developers

Educational Websites

Demo Projects

Open Source Repositories

Anything that cannot become a customer.

---

# Confidence

Every inferred market relationship should contain

Confidence

Evidence Required

Supporting Relationships

Conflicting Relationships

The system should know why it believes something.

---

# Reflection

Before returning the graph

Ask

Have I confused integrations with customers?

Have I confused competitors with buyers?

Am I optimizing for lead quantity instead of fit?

Are there multiple ICPs?

Should multiple search strategies be generated?

Should the Business Graph be revisited?

If confidence is low

Return to Business Understanding.

---

# Output

The engine returns a Market Knowledge Graph.

It extends the existing graph instead of creating a new object.

Every downstream module consumes this graph.

No downstream module should infer market knowledge again.

---

# Success Criteria

Given only a website,

the engine should produce enough market understanding that a human sales strategist could immediately begin researching potential customers without asking the founder a single additional question.

The output should represent how an experienced GTM strategist thinks, not how a keyword search engine thinks.