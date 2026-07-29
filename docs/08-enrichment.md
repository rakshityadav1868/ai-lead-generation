# Enrichment

**Last updated: 2026-07-17**

## Live product

| Field | Source |
|-------|--------|
| Name, title, company, LinkedIn URL | Clay people search |
| Signal / reason / proof | Clay mapping + hiring proof URL |
| Profile photo | **unavatar.io/linkedin/{slug}** |
| **Company size / HQ / industry / description** | **Company enrich** after people search (`internal/clay/company_enrich.go`) |
| Email / phone | Optional later (providers may exist in code; not required for Contacts list) |

### Company enrich (firmographics)

**Default = fast mode (no hang, no extra Clay calls):**  
People search already applies `company_sizes` filters. The gate uses name heuristics + any size fields already on the person row.

**Opt-in network enrich** (only if you need LinkedIn-accurate 501–1K bands):

| Path | Env | Speed |
|------|-----|--------|
| *(default)* filters + heuristics | none | **instant** |
| Webhook batch | `CLAY_COMPANY_ENRICH_URL` | depends on hook |
| Clay Function/routine | `CLAY_COMPANY_ROUTINE_ID` | credits, slower |
| Per-company Clay companies search | `CLAY_COMPANY_ENRICH_SEARCH=1` | **slow — avoid** |

`CLAY_COMPANY_ENRICH=0` force-off. Budget caps: `CLAY_COMPANY_MAX_PER_RUN`, `CLAY_COMPANY_ENRICH_BUDGET_SEC`.

Clay free people search does **not** return full company About. Per-company enrich is optional and not required for discovery to stay fast.

## Historical

**Product discovery path:** company About / description comes **only from Clay**
(FIND COMPANIES / people firmographics). Scout does **not** scrape company
websites, run headless Chrome, fetch DuckDuckGo snippets, or read LinkedIn
profiles for data. LinkedIn is used only for outbound automation.

Earlier research/crawl packages under `internal/research` may still exist for
CLI experiments — they are **not** the default dashboard discovery path.

## Related

- [07-discovery.md](07-discovery.md)  
- [01-product.md](01-product.md)  
