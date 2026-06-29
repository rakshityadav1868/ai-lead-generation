# System Architecture

## Overview

The platform consists of multiple AI modules connected through a single orchestrator.

The user interacts with only one interface.

Input

Website URL

Every other step is executed automatically.

---

# High Level Flow

Website

↓

Crawler

↓

Business Understanding

↓

Market Understanding

↓

Discovery Engine

↓

Candidate Company Database

↓

Research Engine

↓

Qualification Engine

↓

Decision Maker Engine

↓

Outreach Engine

↓

User Dashboard

---

# Product Philosophy

The architecture follows one simple rule.

Never ask the user for information that can be inferred.

Every module should attempt to infer information before requesting manual input.

The user should never define:

- ICP
- Keywords
- Industries
- Company Size
- Competitors
- Buying Signals

The AI owns those decisions.

---

# Core Components

## 1. Crawler

Purpose

Collect raw information.

Input

Website

Output

Raw markdown

Responsibilities

Homepage

About

Pricing

Features

Integrations

Customers

Blog

Documentation

Never performs reasoning.

Only extracts data.

---

## 2. Business Understanding

Consumes

Raw website data.

Produces

Business Intelligence

Responsibilities

Understand

Product

Industry

Business Model

Target Customer

Pricing

Features

Use Cases

Integrations

Competitors

Output

Structured JSON

---

## 3. Market Understanding

Consumes

Business Intelligence

Produces

Market Intelligence

Responsibilities

Determine

Customer Segments

Buyer Personas

Problems Solved

Buying Triggers

Negative Targets

Industries

Search Opportunities

Integrations

Decision Makers

Output

Market Graph

---

## 4. Discovery Engine

Consumes

Market Intelligence

Produces

Candidate Companies

Responsibilities

Generate search strategies.

Search multiple public sources.

Merge discoveries.

Remove duplicates.

Apply lightweight filters.

Never qualify.

Only discover.

---

## 5. Candidate Database

Purpose

Temporary storage for discovered companies.

Stores

Company Name

Website

Discovery Source

Discovery Timestamp

Basic Metadata

No research yet.

---

## 6. Research Engine

Consumes

Candidate Companies

Produces

Research Objects

Runs multiple research modules.

Identity

Business

Growth

Buying Signals

Intent

Pain Detection

Technology

Competition

Trust

Decision Makers

Every module operates independently.

Each module returns

Facts

Evidence

Confidence

Source

Timestamp

No module makes decisions.

---

## 7. Qualification Engine

Consumes

All Research Objects

Produces

Recommendation

Responsibilities

Weight signals.

Apply rules.

Apply negative rules.

Calculate confidence.

Reject poor companies.

Recommend only high-confidence companies.

Every recommendation must explain itself.

---

## 8. Decision Maker Engine

Consumes

Qualified Companies

Produces

People

Research

Founder

CEO

Sales

Marketing

RevOps

Authority

Public Activity

Best Contact

---

## 9. Outreach Engine

Consumes

Everything.

Produces

Email

LinkedIn

Follow-up

Every message should use

Research

Pain

Buying Signals

Timing

Decision Maker

Never generic templates.

---

# Orchestrator

The orchestrator is the brain of the platform.

It coordinates every module.

Responsibilities

Schedule execution.

Handle retries.

Cache results.

Manage queues.

Pass outputs between modules.

Maintain execution order.

Recover from failures.

The orchestrator never performs research.

It coordinates research.

---

# Reflection Layer

After every major stage the system should validate itself.

Questions

Did I understand the business correctly?

Do I have enough evidence?

Did I search enough sources?

Could I have misunderstood the customer?

Did I confuse integrations with competitors?

Should Discovery run again?

Should Research gather more evidence?

Reflection exists to reduce hallucinations.

---

# Data Philosophy

Every fact should have

Source

Timestamp

Confidence

Evidence

No fact should exist without evidence.

---

# Confidence Philosophy

The AI never generates confidence.

The AI generates evidence.

The Qualification Engine generates confidence.

Evidence

↓

Rules

↓

Confidence

Never

LLM

↓

Confidence

---

# Engineering Rules

Every module should be

Independent

Composable

Replaceable

Observable

Testable

Every module should expose

Input

Output

Execution Time

Logs

Evidence

Confidence

No module should directly call another module.

Communication must happen through the orchestrator.

---

# Design Principles

The platform optimizes for

Research Quality

Explainability

Evidence

Precision

Automation

The platform does NOT optimize for

Lead Quantity

Mass Outreach

Email Volume

Cold Email Automation

Spam

---

# Constitution

Every future feature must improve at least one of the following.

Discovery Quality

Research Quality

Qualification Quality

Explainability

Automation

If a feature improves none of these, it should not be added to the MVP.

---

# North Star

The system should become capable of answering one question better than any human researcher.

"If you had only one hour today, which companies deserve your attention, and why?"