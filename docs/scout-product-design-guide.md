# Scout — Product, System & Design Guide

**Product name:** Scout  
**Codebase:** `ai-lead-generation`  
**Document purpose:** Single reference for product behavior, system architecture, dashboard features, and frontend design — for designers, PMs, and engineers planning full UI/UX work.  
**Last updated:** 2026-07-19  

---

## Table of contents

1. [What Scout is](#1-what-scout-is)
2. [Problem and positioning](#2-problem-and-positioning)
3. [Who uses Scout](#3-who-uses-scout)
4. [Product principles](#4-product-principles)
5. [End-to-end user journey](#5-end-to-end-user-journey)
6. [How Scout works (system)](#6-how-scout-works-system)
7. [Discovery, signals & contacts](#7-discovery-signals--contacts)
8. [Company classification layer](#8-company-classification-layer)
9. [Outbound & LinkedIn](#9-outbound--linkedin)
10. [Dashboard features (by surface)](#10-dashboard-features-by-surface)
11. [Onboarding wizard](#11-onboarding-wizard)
12. [Frontend architecture](#12-frontend-architecture)
13. [Information architecture](#13-information-architecture)
14. [Design system & visual language](#14-design-system--visual-language)
15. [Key UI components & patterns](#15-key-ui-components--patterns)
16. [Data model (product view)](#16-data-model-product-view)
17. [States, empty states & edge cases](#17-states-empty-states--edge-cases)
18. [Permissions, auth & safety](#18-permissions-auth--safety)
19. [Design opportunities & open product space](#19-design-opportunities--open-product-space)
20. [Glossary](#20-glossary)

---

## 1. What Scout is

Scout is an **AI sales agent product** for B2B teams. It turns a company website (and light setup) into a continuously running pipeline that:

1. **Understands** the user’s business and ICP (ideal customer profile).  
2. **Discovers** real people who match that ICP with a *buying signal* (job change, hiring, ICP match).  
3. **Surfaces** them in **Contacts** with score, signal, proof, and buyer-fit context.  
4. **Classifies** the *companies* those people work at (who they sell to, market size, product category).  
5. **Supports LinkedIn outbound** — connection requests and messages — with safety caps (optional automation).  

### One-line pitch

> Scout finds warm, ICP-matching people for your B2B product and tells you *why* they’re here — then helps you reach them on LinkedIn without turning into a spam tool.

### What Scout is *not*

| Not this | Why |
|----------|-----|
| A CRM | It recommends and stages outreach; it does not replace pipeline stages for the whole company. |
| A cold list dump / data marketplace | Leads are signal-based and append-only, not a static purchased dump. |
| LinkedIn scraping for discovery | Discovery uses Clay (server-side). The user’s LinkedIn is for **outbound only**. |
| Fully autonomous spam | Default auto-invite is off; dry-run is safe; caps exist (e.g. ~10 invites / 10 messages per 24h). |
| Clay-branded UI | Clay is infrastructure; end users see Scout. |

---

## 2. Problem and positioning

### The real bottleneck

Finding *names* is cheap. The expensive work is:

- Knowing who actually matches the ICP  
- Knowing *why now* (job change, hiring, fit)  
- Avoiding companies that look right by keyword but can’t buy (tiny markets, wrong buyer, pure operators)  
- Reaching people without burning a LinkedIn account  

### Positioning

Most tools optimize for **more leads**. Scout optimizes for **better decisions**:

> If you only had time to contact ten people this week, which ten — and why?

### Competitor space (product language)

- **List tools** (Apollo, Cognism, etc.): volume firmographics.  
- **Engagement tools** (Nooks, Mixmax, etc.): dialers/sequences.  
- **Scout:** continuous *intent + ICP people* + company *buyer-side* classification + optional safe LinkedIn send.

Differentiation to design around:

- Explainable signals and fire scores  
- Buyer-fit reasons (not domain fluff)  
- **Competitor vs Partner** badges (user-relative product category)  
- Hidden leads with reasons (quality made visible)  

---

## 3. Who uses Scout

| Persona | Goal | Time budget | Primary surfaces |
|---------|------|-------------|------------------|
| **Founder / operator** | Shortlist of people worth contacting | Minutes/day | Onboarding → Agents → Contacts |
| **SDR / early sales** | Steady warm list + outreach queue | Daily workflow | Contacts, Queue, Outreach, Inbox |
| **Agency / GTM consultant** | Repeatable setup per client | Multi-campaign | Agents, Settings, Analytics |

### Mental model for the user

- They create **one agent** (campaign) per product/ICP.  
- The agent **listens** on a cadence (~14 hours).  
- **Contacts** fill with people (1-by-1 feel while listening).  
- They review fit, then connect LinkedIn and (optionally) automate invites.  

---

## 4. Product principles

These are product rules that the design should reinforce, not fight:

1. **URL-first, low input** — Start from website; don’t force a long form before value.  
2. **Evidence over hype** — Every contact should show signal + why (+ proof when available).  
3. **Unknown > hallucination** — Prefer “not classified / missing about” over fake certainty.  
4. **Append-only contacts** — New discovery never wipes existing people.  
5. **Discovery ≠ LinkedIn session** — Finding leads must not depend on the user’s LinkedIn login.  
6. **Account safety** — Caps, dry-run defaults, manual-first outbound.  
7. **Hide with reason, never silent delete** — Filtered companies stay retrievable with explanation.  
8. **User-relative competition** — “Competitor” is about *your* product category vs *their* product category, not a global flag.  

---

## 5. End-to-end user journey

```
Sign up (Supabase)
    │
    ▼
Onboarding wizard (incomplete users forced here)
    │  1. Business  — website URL → crawl + business profile
    │  2. Goals     — campaign name, tone, pain points, product category
    │  3. ICP       — industries, sizes, titles, regions, exclusions
    │  4. Launch    — create agent + first discovery batch
    ▼
Authenticated app shell
    │
    ├── Dashboard   — KPIs + pulse
    ├── Agents      — list + agent workspace (contacts live feed)
    ├── Contacts    — all people + buyer fit + hide/unhide
    ├── Inbox       — conversations
    ├── Analytics   — rates & aggregates
    └── Settings    — LinkedIn, locale, workspace
```

### Happy path (first session)

1. User signs in.  
2. Completes Business → Goals (including **product category**) → ICP → Launch.  
3. Lands on agent **Contacts** tab with “Finding leads…” empty state.  
4. Within minutes, people stream in (job change / hiring / ICP match).  
5. User sees fire score, signal, buyer fit, occasional Competitor/Partner badges.  
6. Connects LinkedIn (Unipile).  
7. Reviews queue / sends invites within caps.  

### Returning session

- Agent continues ~14h discovery batches.  
- Contacts list grows (deduped by LinkedIn identity).  
- Hidden banner shows how many leads were filtered and why.  
- Outbound meter shows invite/message usage.  

---

## 6. How Scout works (system)

### High-level architecture

```
┌──────────────────────────────────────────────────────────┐
│  Next.js dashboard  (frontend/dashboard)                 │
│  · Supabase Auth                                         │
│  · Server Actions + Postgres (read contacts, agents)     │
│  · Calls Go API for jobs / classification / LinkedIn     │
└────────────────────────────┬─────────────────────────────┘
                             │ HTTPS  /v1/*
                             ▼
┌──────────────────────────────────────────────────────────┐
│  Go API  (cmd/server via cmd/backend)                    │
│  · Onboarding jobs (business, strategy, ICP, plan)       │
│  · Agent launch + Clay discovery                         │
│  · Company classification (deepseek-v4-flash)            │
│  · Visibility / hide / competitor corrections            │
│  · Outbound scheduler (invites, accepts, messages)       │
└───────────┬──────────────────────────┬───────────────────┘
            │                          │
            ▼                          ▼
     PostgreSQL                   Clay Public API
     (source of truth)            (people / companies search)
            │
            ▼
     Unipile (optional)
     LinkedIn connect / invite / message
```

### Responsibility split (important for design)

| Layer | Owns | Does not own |
|-------|------|--------------|
| **Dashboard UI** | Layouts, empty states, tables, settings UX | Calling Clay directly |
| **Dashboard server** | Auth, listing people, server actions | Heavy LLM classification (Go) |
| **Go backend** | Jobs, discovery, classify, outbound | User passwords |
| **Postgres** | Campaigns, people, classifications | Presentation |
| **Clay** | Search directory | Sending messages |
| **Unipile** | LinkedIn session | Finding leads |

### Job model

Long work runs as **async jobs** with stages (progress UI polls `GET /v1/jobs/{id}`):

- Business analyze  
- Campaign suggest / strategy  
- ICP generate  
- Plan generate  
- Agent launch (export ICP → Clay find → qualify → ingest → classify)  
- Discovery re-run (mixed)  
- LinkedIn invite / accept check  

Design implication: onboarding and launch must show **calm progress**, not infinite spinners without stages.

---

## 7. Discovery, signals & contacts

### Discovery cadence

- Default product path: **company-first Clay search**  
  1. Search companies matching ICP size / geo / software-ish industries  
  2. Company-fit gate (heuristics on description / industry)  
  3. Pull **one** top-title person per surviving company  
- Fallback: people-first search when configured  
- Batch cadence: ~**14 hours** when agent is running + leads sourcing enabled  
- Target order of magnitude: tens of new unique people per run (not thousands)

### Signal kinds (shown in Contacts)

| Signal | User-facing meaning | Source label examples |
|--------|---------------------|------------------------|
| **Job change** | New role within ~150 days | “Job change &lt;150d”, “Strategic window…” |
| **Hiring** | Company hiring for ICP-like roles | “Hiring” |
| **Matches ICP** | Fit without a timed trigger | “Matches your ICP” |

Each contact should ideally carry:

- **Signal** (short label)  
- **Why** (one–two lines)  
- **Proof** (LinkedIn post or profile URL when available)  
- **Photo** (LinkedIn avatar via unavatar fallback)  

### Fire score (1–3 🔥)

Not company quality — **person + signal priority**:

| Fires | Score band | Rough meaning |
|-------|------------|---------------|
| 🔥🔥🔥 | ≥ 80 | Hot: strong signal + senior title |
| 🔥🔥 | 55–79 | Warm: solid fit |
| 🔥 | &lt; 55 | Cool: weaker trigger / junior / ICP-only |

Inputs: signal type base, title seniority, proof quality, small jitter.  
**ICP-only** contacts are capped so they rarely hit 3 fires without a timed signal.

### Deduping

- Identity key on LinkedIn vanity/profile (handles renames)  
- Invalid / non-`/in/` LinkedIn URLs dropped  
- Discovery is append-only  

---

## 8. Company classification layer

This is the quality system that goes beyond keyword filters.

### Why it exists

Keyword fit can pass:

- Government sellers with “AI platform”  
- Named-account enterprise tools with tiny addressable markets  
- Pure operators labeled “Financial Services”  

Classification asks the **buyer-side** question:

> Who does this company sell to, and how large is that buyer market?

### Global store (computed once per company)

Stored fields (user-agnostic):

| Field | Meaning |
|-------|---------|
| `sells_to_type` | b2b / b2c / b2g / mixed |
| `sells_to_industry[]` | Closed vertical enum (who the *customer* is) |
| `buyer_market_size` | under_1k … over_100k |
| `buyer_org_size` | smb / mid_market / enterprise / mixed |
| `sales_motion` | self_serve / sales_led / procurement / … |
| `product_category` | What they sell (lead_generation, sales_engagement, …) |
| `product_category_confidence` | Separate from buyer confidence |
| `confidence` + `reason` | Buyer-side confidence + short reason |

**Input must be company About text** (not domain TLD). Without About: “not classified” — never domain guessing.

### Matching (per user / campaign)

- **Hide** when company fails optional ICP dimensions (type, industry, min market, excluded motion).  
- **Never delete** — `lead_visibility` stores auto_hidden / unhidden / user hidden.  
- **Flag only** for competitors, partners, low confidence.  

### Competitor / Partner matrix (user-relative)

User declares **product category once** (onboarding Goals).

```
                    Same buyers              Different buyers
Same category       🔴 Competitor            🟡 Adjacent
Different category  🟢 Partner*              ⚪ No badge (normal)
```

\* Partner requires **buyer overlap** *and* complementary product pair  
(e.g. lead_generation × sales_engagement). Not every other category.

Examples for a **lead generation** user:

| Company | Category | Badge |
|---------|----------|-------|
| Algominds | lead_generation | Competitor |
| Nooks / Mixmax / ConnectAndSell | sales_engagement | Partner |
| Vector (ads → marketers) | lead_generation | Adjacent |
| Onyx IQ (banks) | vertical_saas | No badge |
| dbt / Tempo | analytics / PM | No badge |

Users can correct with **Competitor / Not competitor** (learning stored; never hide on competitor alone).

### UI surfaces for classification

- Contacts column **Buyer fit**  
- Badges: Competitor / Partner / Adjacent only (not on every row)  
- Banner: “N leads hidden” with reason breakdown + link to Hidden filter  
- Actions: Reject (hide), Unhide, mark competitor  

---

## 9. Outbound & LinkedIn

### Principles

- LinkedIn is for **invites & messages**, not discovery.  
- Auto-outreach **default off**.  
- Caps (order of magnitude): **10 invites / 10 messages per rolling 24h** per account.  
- Dry-run mode available for safety.  

### Flow

```
Warm contacts ranked
    → queued linkedin_invites
    → claim within budget window
    → send connect (Unipile / browser fallback)
    → accept check
    → optional first message (cap)
```

### Agent workspace modules

- Lead discovery status (next run, last run, contacts count)  
- LinkedIn connection status  
- Invite / message meter  
- “Connect LinkedIn” CTA → Settings / senders  

Design: make caps and “not connected” **visible and non-scary** — safety is a feature.

---

## 10. Dashboard features (by surface)

### Global shell (authenticated)

| Element | Role |
|---------|------|
| **Sidebar** | Nav: Dashboard, Agents, Contacts, Inbox, Analytics, Settings |
| **Brand** | Scout + sparkles mark |
| **User strip** | Name / email, agent pulse |
| **Lead search banner** | Toast while a discovery batch is running |
| **Main column** | max-width ~6xl, cream field |

### Dashboard (`/dashboard`)

**Purpose:** At-a-glance health of the GTM engine.

Typical content:

- KPI cards (agents active, decision makers / contacts, qualified, drafts, replies)  
- Recent activity or recent contacts  
- Pulse of agents listening  

**Design job:** Answer “is Scout working for me today?” in under 5 seconds.

### Agents (`/agents`, `/agents/[id]`)

**List**

- Cards per agent: name, ICP summary, status Running/Paused, stats  

**Agent workspace tabs**

| Tab | Purpose |
|-----|---------|
| **Overview** | Snapshot, drafts count, health |
| **Contacts** | Live feed of people for this agent (primary) |
| **Queue** | Invite queue / pending connects |
| **Outreach** | Draft messages to approve / edit |
| **Activity** | Timeline of discoveries & actions |
| **Settings** | Sourcing toggle, LinkedIn senders, flags |

**Contacts tab behavior**

- Polls while agent is **listening** (running + sourcing on)  
- Soft highlight on newly arrived rows  
- Empty listening state: small white chip **“Finding leads…”** + calm copy  
- Full table when leads exist (shared `ContactsView`)  

### Contacts (`/contacts`)

**Purpose:** Cross-campaign (or workspace) list of qualified people.

**Table columns (current)**

| Column | Content |
|--------|---------|
| Contact | Avatar, name, LinkedIn, title, company |
| Signal / Why | Signal label + why + proof link |
| Buyer fit | Classification reason, badges, product category |
| Score | Fire icons (1–3) |
| Outreach step | Contacted / Replied / etc. |
| Created | Timestamp |
| Source | Channel label |
| Actions | Competitor corrections, Reject, Unhide |

**Filters**

- All contacts / Hidden / Qualified / Contacted / Replied / Meeting Booked  
- Search by name, company, role  

**Hidden banner**

- Only when `hidden > 0` and not already on Hidden tab  
- Lists reason aggregates  
- CTA: “Review hidden leads”  

### Inbox (`/inbox`)

Conversations with unread state; LinkedIn / email channels as available.

### Analytics (`/analytics`)

Aggregates: qualification rate, reply rate, top signals / industries (from stored GTM data).

### Settings (`/settings`)

Workspace, LinkedIn connect/disconnect, outbound locale, account preferences.

---

## 11. Onboarding wizard

**Route prefix:** `/onboarding/*`  
**Shell:** Centered column, cream background, soft leaf wash, stepper, no main sidebar.

### Steps (product path)

| Step | Route | User does | System does |
|------|-------|-----------|-------------|
| **Business** | `/onboarding/business` | Paste website URL | Crawl + LLM business profile job |
| **Goals** | `/onboarding/goals` | Name campaign, goals, pain points, **product category** | Suggest campaign, save strategy job |
| **ICP** | `/onboarding/icp` | Titles, industries, sizes, regions, exclusions | Generate / save ICP |
| **Launch** | `/onboarding/launch` | Confirm launch | Create agent + first Clay batch + classify |

Legacy routes (`discovery`, `plan`, `linkedin`) may redirect into the slim path.

### Product category (Goals)

Closed dropdown — single choice, used later for competitor/partner matrix. Examples:

- Lead generation / prospecting  
- Sales engagement / dialer  
- Data enrichment  
- CRM, sales intelligence, vertical SaaS, …  

**Copy principle:** “One choice. Used to flag competitors and partners among leads — not a global label on those companies.”

### Onboarding UX rules for design

- Always save progress; step is durable.  
- Job progress component for multi-minute LLM/crawl work.  
- Never dump the user into an empty dashboard mid-wizard.  
- Incomplete onboarding hard-redirects from app shell.  

---

## 12. Frontend architecture

### Apps

| App | Path | Role |
|-----|------|------|
| **Marketing site** | `frontend/` | Landing, marketing sections |
| **Product dashboard** | `frontend/dashboard/` | Auth, onboarding, app |

This guide focuses on **`frontend/dashboard`** (Scout product).

### Stack

- **Next.js** App Router  
- **React** client components where interactive  
- **Supabase Auth** (session, OAuth, password)  
- **Postgres** via server-side SQL client (`lib/db`)  
- **Server Actions** (`"use server"`) for mutations  
- **Go API** (`GO_API_URL`) for heavy jobs  
- **Tailwind v4** + custom theme tokens  
- **Framer Motion** for light transitions  
- **Lucide** icons  

### Directory map (dashboard)

```
frontend/dashboard/
├── app/
│   ├── page.tsx                 # Sign-in
│   ├── layout.tsx               # Root fonts, metadata
│   ├── globals.css              # Design tokens, animations
│   ├── auth/                    # Callback, error, password
│   ├── onboarding/              # Wizard routes
│   └── (app)/                   # Authenticated shell
│       ├── layout.tsx           # Sidebar + banner + onboarding gate
│       ├── dashboard/
│       ├── agents/
│       ├── contacts/
│       ├── inbox/
│       ├── analytics/
│       └── settings/
├── components/
│   ├── Sidebar.tsx
│   ├── ContactsView.tsx
│   ├── AgentCard.tsx
│   ├── agent/AgentWorkspace.tsx
│   ├── onboarding/*
│   ├── auth/*
│   └── ui.tsx                   # Card, Avatar, PageHeader, badges
└── lib/
    ├── auth/
    ├── api/                     # Server actions: contacts, agents, …
    ├── db/repositories/         # SQL → row types
    ├── data.ts                  # UI domain types (Contact, Agent, …)
    ├── onboarding/
    └── supabase/
```

### Data flow for Contacts (critical)

```
Browser
  → page.tsx (RSC) getContacts()
    → processGtmData()
      → PeopleRepository.getAll(campaignId)  // SQL join people + companies + classification + visibility
      → buildGtmData()                       // map rows → Contact[], fire score, relation badges
  → ContactsView (client)                    // filters, actions, unhide/hide
    → correctRelation / hideContact server actions
      → Go /v1/classification/* or SQL
```

**Postgres is source of truth.** The dashboard mostly *reads* Postgres and *orchestrates* Go jobs; it does not re-implement Clay.

### Auth gate

1. Middleware protects app routes.  
2. `(app)/layout` double-checks session.  
3. If onboarding incomplete → redirect `/onboarding`.  
4. Supabase session user ≠ always same as `users.id` (mapped via onboarding context `dbUserId`).  

---

## 13. Information architecture

### Primary nav

```
Dashboard
Agents
  └── Agent detail (tabs)
Contacts
Inbox
Analytics
Settings
```

### Object hierarchy

```
User
 └── Campaign (= Agent in UI)
      ├── ICP / filters / product_category
      ├── Discovery batches
      ├── People (Contacts)
      │    ├── Signal evidence
      │    ├── Company (stub + class_company_id)
      │    └── Visibility (hidden / unhidden)
      ├── LinkedIn invites / messages
      └── Outreach drafts
```

### Naming in UI vs code

| UI | Code |
|----|------|
| Agent | Campaign + agent stats row |
| Contact | Person + contacts channels |
| Buyer fit | Company classification |
| Competitor / Partner | Relation matrix (computed) |
| Fire score | Confidence 0–100 → 1–3 🔥 |
| Finding leads | Listening empty state |

---

## 14. Design system & visual language

### Brand

- **Name:** Scout  
- **Mark:** Sparkles icon in leaf-700 rounded square  
- **Tone:** Calm, competent, founder-friendly — not cyberpunk sales tooling  

### Color tokens (from `globals.css`)

| Token | Approx role |
|-------|-------------|
| `cream` `#faf9f5` | Page background |
| `paper` `#f4f2ec` | Soft panels / hover |
| `ink` `#17201a` | Primary text |
| `ink-soft` `#3c463f` | Secondary text |
| `mist` `#68736b` | Tertiary / labels |
| `leaf-*` | Brand green (active nav, CTAs, partner) |
| `amber-*` | Warnings, adjacent, hidden banner |
| `violet-*` | Accents / avatars |
| Red soft | Competitor badge / reject |

### Typography

- **UI sans:** Inter  
- **Display / headings:** Instrument Sans  
- **Serif accent:** Instrument Serif italic for emphasis words in headings  

### Elevation & shape

- Cards: `rounded-2xl`, soft borders `ink/8`  
- Controls: `rounded-xl`, height ~36–44px  
- Shadows: soft / lift / float CSS variables  
- Focus: leaf ring (`focus-visible:ring-leaf-500`)  

### Motion

- Contact row enter: `contactIn` (~0.45s)  
- Pulse dot for live status  
- Finding-leads shimmer on empty chip  
- Respect `prefers-reduced-motion`  

### Density

- Tables are **information-dense** (sales tool), but copy stays short.  
- Prefer one-line reasons (max ~15 words in classification).  
- Don’t badge every row — empty badge area means “normal lead”.  

---

## 15. Key UI components & patterns

### PageHeader

Title + subtitle. Used on Contacts, Inbox, Analytics, Settings.

### ContactsView

Shared table for global Contacts and Agent Contacts tab.

**Patterns:**

- Search + select filters  
- Lead count text  
- Hidden summary banner  
- Row hover actions  
- Avatar with photo fallback to initials  

### FireScore

Three fire emoji with opacity fill; tooltip `Fit score X / 100`.

### Status badges

- Agent Running / Paused  
- Contact status (Qualified, Draft Ready, Contacted, Replied, Meeting Booked)  
- Relation: Competitor (red), Partner (leaf), Adjacent (amber)  

### JobProgress (onboarding)

Polls job stages; shows label + progress. Retry on failure.

### Empty states

| Context | Tone | Content |
|---------|------|---------|
| Listening, 0 contacts | Calm / live | White chip “Finding leads…” + “Listening for the first match” |
| Not listening, 0 contacts | Neutral | “No contacts found.” |
| LinkedIn not connected | Actionable | Connect CTA + caps explanation |

### Forms

- FieldLabel + TextField + TagEditor  
- Leaf primary buttons; ink primary for secondary emphasis  
- Errors via ErrorNote  

---

## 16. Data model (product view)

### Core tables (conceptual)

| Table | Product meaning |
|-------|-----------------|
| `users` | Account |
| `business_profiles` | Understanding of user’s company |
| `campaigns` | Agent ICP + product_category + classification filter |
| `people` | Contacts |
| `companies` | Employer stubs + `class_company_id` |
| `company_registry` / `company_classification` | Global firm buyer/product profile |
| `lead_visibility` | Hide / unhide per person |
| `linkedin_invites` | Outbound queue |
| `agents` | Stats, sourcing enabled, last run |
| `jobs` | Async work |

### Contact (UI type) — fields designers should know

- Identity: name, photo, linkedin, company, role  
- Intent: signal, why, proofUrl, proofKind, source  
- Priority: confidence → fires  
- Pipeline: status, createdAt  
- Classification: sellsToType, industries, market, motion, productCategory, reason  
- Relation: competitor \| partner \| different_market \| normal \| unknown  
- Visibility: isHidden, hideReason  

---

## 17. States, empty states & edge cases

### Agent states

| State | UI |
|-------|-----|
| Running + sourcing | Listening, finding leads |
| Running + sourcing off | Quiet; no new discovery |
| Paused | Explicit paused badge |
| Scheduling next run | “Next run: Scheduling…” |

### Classification states

| State | Buyer fit column |
|-------|------------------|
| Classified high conf | Short reason + optional market |
| Classified low conf | Reason + “· review” |
| Missing About | “Not classified — need company About” |
| Auto-hidden | Row only in Hidden filter; reason in banner |

### Edge cases to design for

- Duplicate people with vanity LinkedIn renames (backend dedupes; UI should not double-count)  
- Photo 404 → initials  
- No LinkedIn connected → discovery still works; outbound blocked with clear CTA  
- All leads hidden by aggressive ICP → banner + unhide path  
- Partner/Competitor mislabel → one-click correction  

---

## 18. Permissions, auth & safety

### Auth

- Supabase email/OAuth  
- Session required for all app routes  
- Server Actions use session + `dbUserId` for multi-tenant SQL  

### Secrets (never in client)

- `DATABASE_URL`, Clay API key, LLM keys, Unipile keys  
- User LinkedIn cookies never in git or client bundles  

### Safety copy

Frame caps and dry-run as **protecting the user’s LinkedIn**, not limiting the product.

---

## 19. Design opportunities & open product space

Use this section as a design backlog map.

### High value

1. **Classification explain panel** — Expand row: market size, motion, product category confidences, “why partner”.  
2. **Hidden leads as a first-class quality product** — Charts of hide reasons over time.  
3. **Partner mode** — Filter Contacts to only integration partners.  
4. **Onboarding preview** — Sample of 5 classified fake/demo companies before launch.  
5. **Agent overview redesign** — Cadence timeline + last batch quality summary.  

### Medium

6. Settings page for product category change post-onboarding.  
7. Bulk unhide by rule (“show all low-market again”).  
8. Mobile-first Contacts cards (current table is desktop-dense).  
9. Analytics: reply rate filtered vs unfiltered cohorts.  

### Visual system

10. Formalize Figma tokens from CSS variables.  
11. Empty-state illustration system (listening / no LinkedIn / zero ICP).  
12. Motion guidelines for “1 lead arrives” delight without noise.  

---

## 20. Glossary

| Term | Definition |
|------|------------|
| **Agent** | A running campaign with ICP + discovery cadence |
| **ICP** | Ideal customer profile (titles, industries, size, geo) |
| **Contact** | A person in the product list with LinkedIn identity |
| **Signal** | Why this person is warm (job change, hiring, ICP) |
| **Fire score** | 1–3 priority icons from fit confidence |
| **Buyer fit** | Company classification (who *they* sell to) |
| **Product category** | What a company sells (global closed enum) |
| **Competitor** | Same product category + overlapping buyers *as you* |
| **Partner** | Complementary product + overlapping buyers |
| **Adjacent** | Same category, different buyers |
| **Hidden** | Filtered by ICP classification match; reversible |
| **Clay** | External people/company search API (infra) |
| **Unipile** | LinkedIn connect/send provider |
| **About** | Company description text used for classification |

---

## Appendix A — API surfaces designers should know exist

| Endpoint / action | User-facing purpose |
|-------------------|---------------------|
| `POST /v1/agent/launch` | Start agent + first lead batch |
| `POST /v1/discovery/run*` | Manual discovery |
| `GET /v1/jobs/{id}` | Progress bars |
| `GET /v1/classification/summary` | Hidden counts |
| `POST /v1/classification/hide|unhide` | Reject / restore |
| `POST /v1/classification/correct` | Competitor feedback |
| `POST /v1/classification/product-category` | Set user’s product category |
| `POST /v1/linkedin/connect/*` | Connect LinkedIn |

---

## Appendix B — File map for design ↔ eng collaboration

| Concern | Primary files |
|---------|----------------|
| Contacts table UI | `components/ContactsView.tsx` |
| Agent workspace | `components/agent/AgentWorkspace.tsx` |
| Nav shell | `components/Sidebar.tsx`, `app/(app)/layout.tsx` |
| Contact data mapping | `lib/api/helper.ts`, `lib/data.ts` |
| Classification actions | `lib/api/classification.ts` |
| Onboarding goals + product category | `components/onboarding/GoalsStep.tsx` |
| Design tokens | `app/globals.css` |
| Backend classify | `internal/companyclass/*` |
| Backend discovery | `internal/clay/*`, `cmd/server/launch_job.go` |

---

## Appendix C — Suggested design principles for a full redesign

1. **Lead with “why”** — Signal and buyer fit should outrank vanity metrics.  
2. **Make quality visible** — Hidden counts and partner/competitor badges are features, not errors.  
3. **Protect attention** — Few badges; strong hierarchy; no label spam.  
4. **Live, not stuck** — Listening states always show *activity* (chip, pulse, next run).  
5. **Safety is premium** — Caps and connect states feel intentional.  
6. **One agent mental model** — Don’t expose Clay, graphs, or engine jargon in the main UI.  
7. **Evidence clickable** — Proof links are first-class.  
8. **Reversible decisions** — Hide/unhide and competitor corrections always available.  

---

## 21. Master design prompt — Landing + Dashboard (≤600 words)

> Copy the block below into Figma AI / v0 / a designer.

---

```
Design high-fidelity UI for Scout, a B2B AI sales agent (Linear × Notion, calm founder tool — not purple AI spam).

PRODUCT
User pastes website → Scout learns ICP → continuously finds warm people (job change, hiring, ICP match) → Contacts with signal, why, fire score (1–3 🔥), buyer-fit (who their company sells to). Rare badges: Competitor / Partner / Adjacent (user product category × buyer overlap). LinkedIn only for capped invites/messages, not discovery. Quality > volume. Never invent facts; missing About = “not classified”.

BRAND
Cream #FAF9F5 bg, paper #F4F2EC panels, ink #17201A, ink-soft #3C463F, mist #68736B.
Leaf greens: #EEF7EF / #3AA05E / #257242 (mark + CTA). Amber = warning/hidden/adjacent. Soft red = competitor only.
Logo: 10px rounded leaf-700 square + white sparkles + “Scout” display sans.
Type: Inter UI; Instrument-style display; one italic serif accent word in heroes only.
Cards white, 16–24px radius, 1px ink/8 border, soft shadow. Buttons 36–44px, 12px radius. Focus leaf ring. Subtle motion; green pulse when live. Copy short, plain; no “Clay/LLM/scrape”.

LANDING (1440 + mobile)
Sticky cream nav: logo | Product How Pricing FAQ | Sign in + Start free.
Hero: left headline “Finds people worth talking to — and tells you why” + subhead + CTAs “Start with your website” / “See how it works” + trust “LinkedIn outreach only · Caps · No cold dump”. Right: floating white Contacts mock (3 rows: Partner chip, normal, job-change) + pill “Finding leads…” + optional amber “6 leads hidden”.
Sections: How it works (4 steps: website → agent live → contacts with proof → LinkedIn caps); Agent card mock (ICP chips, 14h cadence, stats); 4 differentiator cards (warm signals, buyer fit, competitor/partner, safe LinkedIn); Pricing 3 tiers; FAQ accordion; Final CTA band; Footer.
DO cream/leaf product realism. DON’T purple gradients, robots, “10x pipeline”, fake charts.

APP SHELL
Left sidebar ~240px: Scout, Dashboard, Agents, Contacts, Inbox, Analytics, Settings; active leaf-50. Main max-w-6xl. Optional top toast “Lead search running…”. Mobile hamburger.

SCREENS
Sign-in: centered cream card.
Onboarding (no sidebar, stepper): Business URL analyze → Goals (name, goals, product category dropdown) → ICP tags → Launch agent + progress.
Dashboard: 4 KPI cards + recent contacts + listening agents.
Agents list: cards (name, Running/Paused, ICP, counts). Empty → launch CTA.
Agent workspace: header + 2 ops cards (Discovery 14h | LinkedIn 0/10 invites) + tabs Overview|Contacts|Queue|Outreach|Activity|Settings.
Contacts (core): search, filters All/Hidden/Qualified/…; if listening+0 leads → dashed empty + white chip “Finding leads…” + “Listening for the first match”; if data → white table Contact|Signal/Why|Buyer fit|🔥|Outreach|Created|Source|actions. Buyer fit: badge ONLY competitor/partner/adjacent (most rows no badge); one-line reason + market; hover Reject / Competitor correction / Unhide. Amber banner when hidden>0 with reason counts. New row soft green flash.
Global Contacts: same table + page header.
Queue/Outreach/Inbox/Analytics/Settings: simple lists, drafts approve, thread, basic charts, LinkedIn connect card.

DELIVER
Design system strip; landing desktop+mobile; app shell; dashboard; agent Contacts empty+filled; global Contacts+hidden banner; onboarding Goals+Launch.
Success: cream/green family; people+why not vanity metrics; rare badges; hidden=quality feature; listening feels alive; LinkedIn=safety not discovery.
Avoid: badge spam, red errors for hidden (use amber), dark-default, Apollo-clone clutter.
```

*End of master design prompt.* (~480 words)

---

---

*This document describes Scout as implemented in the monorepo as of July 2026, including the company classification and competitor/partner matrix. For deployment topology see `docs/railway-deploy.md`. For engineering API details see `docs/05-api.md`.*
