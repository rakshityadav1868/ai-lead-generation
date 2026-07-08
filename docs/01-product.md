# Product PRD

# Product Name

> Working Name: (Decide Later)

---

# Vision

Build an AI SDR that continuously discovers high-quality companies, identifies the right decision makers, prepares personalized LinkedIn outreach, and manages conversations from a single workspace.

Instead of giving users another lead database, the product acts like an AI sales employee that understands the business, continuously searches for opportunities, and prepares qualified prospects for outreach.

---

# Problem

Outbound sales today is fragmented.

Sales teams spend hours:

- Understanding their own ICP
- Searching LinkedIn
- Researching companies
- Filtering bad leads
- Finding decision makers
- Writing personalized messages
- Tracking conversations

Most of this work is repetitive.

Existing tools either provide huge databases with poor lead quality or automate outreach without deeply understanding the business.

Users still spend significant time deciding who they should contact.

---

# Solution

Our platform builds an AI SDR.

The AI understands the user's business once.

It continuously searches for new companies matching the ICP.

It researches companies.

It qualifies them.

It discovers decision makers.

It prepares LinkedIn outreach.

It monitors new opportunities every few hours.

The user only reviews leads and approves outreach.

---

# Target Users

Primary Users

- SaaS Founders
- Startup Founders
- Sales Teams
- Growth Teams
- Agencies doing outbound
- Consultants selling B2B services

---

# Core Philosophy

The AI should do the repetitive work.

The human should make important decisions.

The platform should reduce research time—not increase it.

Every recommendation should be explainable.

---

# Product Workflow

Website

↓

AI understands the business

↓

User completes onboarding

↓

AI builds a discovery strategy

↓

User creates an AI Agent

↓

Agent continuously discovers companies

↓

Agent enriches company data

↓

Agent qualifies opportunities

↓

Agent finds decision makers

↓

User reviews qualified leads

↓

User generates personalized LinkedIn messages

↓

User approves outreach

↓

LinkedIn conversations are managed inside the platform

---

# Product Principles

## AI reasons.

AI should understand businesses, generate strategies, qualify leads, and generate personalized outreach.

---

## Deterministic code executes.

Discovery, crawling, deduplication, scheduling, caching, and filtering should be deterministic.

---

## One responsibility per phase.

Discovery finds companies.

Enrichment collects facts.

Qualification makes decisions.

Personalization writes messages.

---

## Background automation.

Agents should continuously search for new opportunities.

The user should never need to manually repeat work.

---

## Human approval.

No LinkedIn message is sent automatically.

Users always review and approve messages before sending.

---

# Core Features

## Business Understanding

Understand the user's business from the website.

Extract:

- Products
- Services
- Industry
- Value Proposition
- Target Customers

---

## AI Onboarding

Ask onboarding questions.

Understand:

- ICP
- Company size
- Geography
- Buying signals
- Competitors
- Goals

---

## AI Planning

Generate a structured lead discovery strategy.

This is generated once and reused.

---

## Discovery

Search multiple public sources.

Discover relevant companies.

Deduplicate results.

---

## Enrichment

Research companies.

Collect:

- Description
- Industry
- Technologies
- Products
- Services
- Hiring
- Buying Signals
- Website
- LinkedIn

---

## Qualification

Determine ICP fit.

Assign:

- HOT LEAD
- QUALIFIED
- LOW PRIORITY
- REJECT

Every decision includes reasoning.

---

## Decision Makers

Find relevant contacts.

Examples:

- Founder
- CEO
- CTO
- VP Engineering
- Head of Customer Support
- Head of Sales

---

## LinkedIn Personalization

Generated only when the user opens a lead.

Generate:

- Connection Request
- First Message
- Follow-up Messages

Nothing is generated in advance.

---

## LinkedIn Inbox

Manage LinkedIn conversations.

Features:

- Conversation history
- AI reply suggestions
- Draft responses
- Follow-up reminders

---

## AI Agent

Agents continuously run.

Responsibilities:

- Find new companies
- Research companies
- Qualify companies
- Discover contacts

Agents do not automatically send LinkedIn messages.

---

# Manual Mode

The user manually starts discovery.

Useful for saving credits.

---

# Agent Mode

The AI automatically runs.

Examples:

- Every 4 hours
- Every 8 hours
- Daily

New opportunities appear automatically.

---

# MVP Scope

Included

✅ Website Understanding

✅ AI Onboarding

✅ Discovery

✅ Enrichment

✅ Qualification

✅ Decision Makers

✅ LinkedIn Personalization

✅ LinkedIn Inbox

✅ AI Agent

---

Not Included

❌ Email Outreach

❌ Gmail Integration

❌ Email Sequences

❌ CRM Integrations

❌ Multi-channel Outreach

❌ Calling

These will be introduced in future versions.

---

# Success Metrics

The product succeeds when users can:

- Understand their business in under 20 seconds
- Complete onboarding in under 5 minutes
- Receive the first qualified leads within 2–3 minutes
- Continuously receive new opportunities without manual work
- Start LinkedIn outreach directly from the dashboard

---

# Long-Term Vision

Become the operating system for AI-powered LinkedIn outbound.

Instead of using multiple tools for research, prospecting, qualification, and messaging, users manage everything from a single AI workspace.

The AI continuously works like a full-time SDR while the user focuses on building relationships and closing deals.