# Product Requirements Document (PRD)

## 1. Executive Summary & Problem Statement

### The Problem We Solve
Outbound B2B lead generation and sales outreach are fundamentally broken today. Businesses face three major challenges:
1. **Irrelevant Targeting:** Cold prospecting is historically noisy and inaccurate. Sales teams target companies based on shallow lists (e.g. basic sector or location filters) rather than true product alignment, leading to wasted effort and high spam rates.
2. **Context-Free Outreach:** Even when target companies are valid, writing highly personalized messages to thousands of prospects at scale is impossible. Generic email templates get ignored, whereas manual research takes too much time.
3. **Stale Pipelines:** Markets move fast. Companies raise funding, launch products, hire new teams, or adopt new technologies daily. Static lists become outdated instantly, and sales teams miss the critical windows of high intent.

### Our Solution
An autonomous, AI-powered B2B outbound pipeline that continuously discovers ideal customers, locates key decision-makers, qualifies leads based on deep product alignment, and drafts highly context-aware outreach. It operates as a set of continuous lead agents that monitor the market and update your sales pipeline automatically.

---

## 2. Target Audience & Personas
- **Founders & Go-To-Market (GTM) Leaders:** Who need a clean, automated pipeline to find new customers without hiring massive sales teams.
- **Sales Development Representatives (SDRs) & Account Executives (AEs):** Who want to skip manual web research and prospect building, focusing only on high-yield, qualified conversations.

---

## 3. User Experience & Application Flow

The entire user journey is divided into five distinct, intuitive stages that the user interacts with through the web interface.

```mermaid
graph TD
    A[1. Business Intake] -->|Analyze URL| B[2. Campaign Setup]
    B -->|Define Targets & Signals| C[3. Discovery Engine]
    C -->|Identify & Scrape| D[4. People Enrichment]
    D -->|Locate Decision Makers| E[5. Qualification & Unified Inbox]
    E -->|Personalized Outreach| F[6. Continuous Lead Agents]
```

### Stage 1: Business Intake (Initial Input)
* **What the User Does:** The user enters their company's website URL.
* **What the User Sees:** 
  - A clean, minimal analysis interface showing that the platform is crawling and analyzing their website.
  - A generated **Business Profile** that summarizes what they sell, their products/features, business model, technologies, and target market positioning.
  - The user can review, edit, and approve this business profile before proceeding.

### Stage 2: Campaign Setup (Short Onboarding)
* **What the User Does:** The user answers a few simple onboarding questions to direct their targeting.
* **What the User Selects:**
  - **Ideal Customer Profile (ICP):** Target industries, target company size ranges (e.g., 10-50 employees), and target geographic regions.
  - **Decision-Maker Persona:** The specific job roles they want to reach (e.g., Founders, CTOs, VP Engineering, Head of Sales).
  - **Buying Signals:** Indicators of immediate intent or fit (e.g., recent funding rounds, hiring activity, specific technology adoption, technology migrations, or product launches).
  - **Exclusions:** Competitors, existing partners, or specific industries to avoid.

### Stage 3: Discovery Engine (Intent-Based Search)
* **What the User Sees:**
  - The system generates an intelligent search strategy based on the Business Profile and Campaign Settings.
  - A live stream of discovered candidate companies appearing in real time.
  - For each company, the interface displays enriched profiles containing description, location, website, tech stack, and recent activity with clickable evidence links showing where this data was found.

### Stage 4: People Enrichment (Locating Buyers)
* **What the User Sees:**
  - Inside the dashboard, the platform reveals the identified key decision-makers matching the campaign persona criteria.
  - Detailed profiles for each person, including their official title, location, LinkedIn link, and the evidence/reasons they match the target persona.

### Stage 5: Qualification & The Unified Inbox
* **What the User Sees:**
  - A unified inbox split into **Qualified** and **Disqualified** leads.
  - For qualified leads, a transparent, plain-English explanation detailing *why* the lead is a fit (e.g. *"Matches ICP: 11-50 employees, Software Development sector, and currently hiring React developers"*).
  - For disqualified leads, a clear explanation showing why they were rejected (e.g. *"Disqualified: Identified as a direct competitor"*).
  - The user can manually override the qualification status if they disagree.

### Stage 6: Personalized AI Outreach & Review
* **What the User Sees:**
  - A custom drafted outreach message tailored to the qualified lead.
  - The message leverages the target company's business context, their tech stack, recent buying signals, and the specific decision-maker's role.
  - A live text editor where they can review, edit, tweak, or regenerate the message before sending it to their CRM or email sequence tool.

### Stage 7: Continuous Lead Agents
* **What the User Does:** The user toggles on a "Continuous Monitor" agent.
* **What the User Sees:**
  - The dashboard updates in the background.
  - Whenever a new company matching their criteria appears, raises funding, or hires for a relevant role, the agent automatically discovers, qualifies, and enriches the lead, prompting the user with a notification in their unified inbox.

---

## 4. Key Differentiators & Values
- **Zero Configuration:** Users do not write complex Boolean search strings or write prompt scripts. The AI extracts business context from their website automatically.
- **Evidence-Backed Data:** Every company property, employee title, and buying signal displays the exact web source where the information was found.
- **Transparent Qualification:** No black-box scores. The AI explains its reasoning in human language so the user can easily trust and verify.
- **Set-and-Forget Pipeline:** Operates as a background agent that continually keeps the pipeline updated with new intent-driven leads.
