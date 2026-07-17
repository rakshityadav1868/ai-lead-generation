# Enrichment

**Last updated: 2026-07-17**

## Live product

| Field | Source |
|-------|--------|
| Name, title, company, LinkedIn URL | Clay people search |
| Signal / reason / proof | Clay mapping + hiring proof URL |
| Profile photo | **unavatar.io/linkedin/{slug}** |
| Email / phone | Optional later (providers may exist in code; not required for Contacts list) |

Clay free people search does **not** return photos. Clay credit “Profile Image URL” functions are optional ops — not required for the product path.

## Historical

Earlier docs described multi-stage **company** enrichment (website crawl, research graph, email finders). That logic may still exist under `internal/research`, `internal/people`, provider bridges — it is **not** the default dashboard discovery enrichment path.

## Related

- [07-discovery.md](07-discovery.md)  
- [01-product.md](01-product.md)  
