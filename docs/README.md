# Scout documentation

**Last full refresh: 2026-07-17**

These docs describe the **live product path** (dashboard + Go API + Clay discovery + LinkedIn outbound). Older “8 independent CLI engines / Voyager company crawl for discovery” material is historical unless marked current.

## Start here

1. [../Readme.md](../Readme.md) — product + local run  
2. [01-product.md](01-product.md) — what Scout is  
3. [02-workflow.md](02-workflow.md) — onboarding → agent loop  
4. [03-architecture.md](03-architecture.md) — components  
5. [07-discovery.md](07-discovery.md) — Clay people search  
6. [13-outbound-automation.md](13-outbound-automation.md) — invites / messages  
7. [railway-deploy.md](railway-deploy.md) — deploy order  

## Reference

| File | Status |
|------|--------|
| [04-database.md](04-database.md) | Core schema; also see migrations `012_outbound_automation.sql` |
| [05-api.md](05-api.md) | Current HTTP routes |
| [06-ai-services.md](06-ai-services.md) | LLM usage (onboarding / drafts) — partially historical |
| [08-enrichment.md](08-enrichment.md) | Historical company enrichment; photos = unavatar |
| [09-qualification.md](09-qualification.md) | Historical qualify engine; warm leads use score on ingest |
| [10-roadmap.md](10-roadmap.md) | Superseded by `business-os/ROADMAP.md` |
| [12-project-structure.md](12-project-structure.md) | Repo layout (updated) |
| [batch-leads-50.md](batch-leads-50.md) | Batch targets / mix |
| [new_arc.md](new_arc.md) | Current product arc |
| [local-agent-arc.md](local-agent-arc.md) | Optional local Voyager agent (not primary discovery) |
| [engineering-principles.md](engineering-principles.md) | Still useful principles |

## Explicitly not the live discovery path

- LinkedIn Voyager / cookie scraping for **finding leads** (removed as product default)
- Clay **function setup** for photos (optional; product uses **unavatar**)
- “Review Mode” / email-fallback-after-invite UI (removed from Agent Settings)
