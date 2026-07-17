# Product — Scout

**Last updated: 2026-07-17**

## Name

**Scout** (dashboard product). Codebase: `ai-lead-generation`.

## Vision

An AI SDR that:

1. Learns the user’s business from a website + goals  
2. Maintains an ICP  
3. Continuously finds **warm people** (not a cold company dump)  
4. Puts them in **Contacts** with a real signal and proof  
5. Supports **LinkedIn outreach** (manual first; optional automation with hard caps)

Not another “buy a million leads” database.

## Problem

Founders and SDRs waste time on:

- Building ICP by hand  
- Searching LinkedIn / tools for who just changed jobs or is hiring  
- Copy-pasting lists into a CRM  
- Risking LinkedIn bans by scraping or blasting from a new account  

## Solution (current)

| Capability | Implementation |
|------------|----------------|
| Understand business | Onboarding: website crawl + LLM (`cmd/server` jobs) |
| ICP | Editable ICP step; drives Clay filters |
| Find people | **Clay Public API** people search |
| Signals | Job change ≤150d, hiring (ICP roles + proof), Matches your ICP |
| Cadence | ~14h discovery batches; target ≥~35 new unique leads / run |
| Contacts | Postgres `people` + contacts; append-only |
| Photos | `unavatar.io/linkedin/{slug}` |
| LinkedIn | Unipile (or legacy) for **connect / invite / message only** |
| Auto-outreach | Optional; **default off**, dry-run default on, ~10/10 per 24h |

## Who it’s for

- B2B SaaS founders  
- Early sales / growth teams  
- Agencies running outbound for clients (multi-campaign per user)

## Product principles (enforced in code/product)

1. **Discovery ≠ LinkedIn session** — user’s LI is for outbound only.  
2. **Never wipe existing contacts** on ICP re-save or discovery re-run.  
3. **Evidence** — each warm lead has a signal kind + reason / proof URL when available.  
4. **Account safety** — low caps; prefer manual outreach while warming a new LI account.  
5. **No silent fake leads** — Clay live path; fixtures only when explicitly enabled for demos.

## What we removed / do not ship as core UI

- Agent “Review Mode” toggle (approve each contact before campaign)  
- “Email fallback after unanswered invite” setting  
- Google sender as live connect (UI: **Coming soon**)  
- Clay branding in end-user UI  
- LinkedIn as discovery source  

## Success metrics (product)

- New ICP-matching people landing in Contacts after launch without user scraping  
- User can manually message from list within minutes of launch  
- Auto-invite never exceeds configured daily caps when enabled  
