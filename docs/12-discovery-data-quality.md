# Discovery Engine — Data Quality, Validation & Research Handoff

**Date:** 2026-07-06
**Scope:** Data-quality, qualification-accuracy, and handoff improvements so the
Research Engine receives clean, information-rich, validated companies. No
architecture redesign — all changes extend the existing parser, qualification,
merge, and graph-output stages and preserve the graph model and downstream
contracts.

---

## 1. LinkedIn company parser rewrite (Voyager-first)

`internal/discovery/linkedin/parser` now parses LinkedIn's **embedded Voyager /
GraphQL JSON** as the primary source (`voyager.go`), with HTML/meta regex only
as a fallback. `CompanyEntity` was extended (additively) with every available
field: canonical (universal) name, tagline, website + website domain, employee
range / company size, follower count, founded year, headquarters, company type,
specialities, **organization URN + organization ID**, logo URL, plus parser
`Source` (`voyager|html|mock`) and `ParserCertainty`. Nothing is inferred —
absent fields stay empty so completeness scoring and enrichment can reason about
gaps.

## 2. Strict parser validation + typed errors

`errors.go` + `validate.go`. `ParseCompany` returns a typed `*ParseError`
(never a partial company) for: non-company kinds; login/auth walls; access
denied; Cloudflare interstitials; rate-limit (error 1015 / 429); CAPTCHA;
human-verification; empty documents; empty or placeholder names ("LinkedIn",
"Access denied", …); and missing organization identifier on a Voyager record.
`Code(err)` / `IsParseError(err)` let callers branch on the reason. Blocked
pages never become `candidate_company` nodes.

## 3. Metadata completeness

`completeness.go` — `Completeness(entity)` returns a weighted 0–100 percentage
(weights sum to 100) and the list of missing fields. A full Voyager record
scores ≥90; the same function shape is mirrored on merged candidates in the
`quality` package.

## 4. Website resolution (`website.go`)

`DomainOf` derives the canonical registrable host (lowercased, `www.`/port
stripped). `IsShortenedURL` detects shorteners/redirectors (bit.ly, lnkd.in,
t.co, …). `ResolveWebsite(url, resolver)` follows a shortener to its final
destination (via a `RedirectResolver` seam — pure/testable, no network in the
parser) before storing, and never stores a shortened URL as canonical.

## 5. `internal/discovery/quality` (new package)

Pure, deterministic, fully unit-tested — no LLM, no network:

- **`Completeness`** on merged candidates (enrichment-aware).
- **`DeriveConfidence`** — evidence-aware confidence (0–100) blended from
  completeness (40%), best evidence confidence (30%), evidence volume (10%),
  website verification (12), and signal richness (≤8), with human-readable
  reasons. Missing metadata lowers confidence but never zeroes it when strong
  evidence exists (recall-first). Replaces the previously hardcoded confidence.
- **`QualityScore`** — blended 0–100 candidate quality used by the gate.
- **`ValidateCandidates`** — the pre-graph quality gate: rejects invalid /
  placeholder names, non-company URLs, missing URLs, and **duplicates**
  (LinkedIn URL, canonical name, website domain), then applies a quality
  threshold that **strong external evidence can override**. Deterministic dedup:
  the higher-quality candidate wins each collision, order-independent. Every
  rejection carries a typed `RejectReason` + detail.
- **Validation reports** (`reports.go`, spec §13): Parser, Metadata (per-field
  coverage + completeness histogram), Signal (evidence-backed %, avg
  confidence), and Graph-Quality (accepted/rejected, duplicate counts,
  rejection-by-reason) reports, assembled into one `DiscoveryReport`.

## 6. Qualification: `NEEDS_ENRICHMENT` + never-reject-on-missing-metadata

`internal/discovery/qualification`. Added the `NEEDS_ENRICHMENT` decision and a
deterministic `reconcile` step (spec §7): a `REJECT` with **no disqualifying
signals** but a website present is downgraded to `NEEDS_ENRICHMENT` (score ≥45)
rather than dropped — missing metadata reduces confidence, it does not
disqualify. Companies with real negative signals keep their `REJECT`. Results
now always carry `MissingDimensions` (computed deterministically) plus optional
LLM `MatchedDimensions` / `FailedDimensions`, so every decision is explainable.
The prompt was extended with these rules (the mock-keyed opening phrase is
preserved so existing tests hold).

## 7. Engine wiring (Stage 8.5: Graph Quality Gate)

`engine.go` runs `quality.ValidateCandidates` before building
`candidate_company` nodes: only accepted (real, unique, above-threshold)
companies enter the graph; the node loop iterates the accepted set. Each
accepted company gets a **meaningful, evidence-derived confidence**, a
`profile_completeness` property, and confidence reasons (replacing the old
hardcoded `80`). The full `DiscoveryReport` is written to
`.discovery/quality_report.json` and summarized in the logs. A dropped
`CompaniesCollected` counter (a pre-existing WIP-refactor regression in the new
worker-pool path) was also restored so collection counts and the parser report
are accurate.

## Tests

- `linkedin/parser`: Voyager extraction of all fields, blocked-page rejection
  (login/access-denied/cloudflare/1015/captcha/human-verify/empty), non-company
  and placeholder rejection, missing-org-id rejection, HTML fallback,
  completeness, domain/shortener/redirect resolution.
- `quality`: completeness, evidence-aware confidence ordering, quality score,
  validation (invalid + dedupe + strong-evidence rescue + deterministic dedup
  winner), and all reports.
- `qualification`: `NEEDS_ENRICHMENT` downgrade of data-poor rejects, retention
  of disqualified rejects, no-website rejects, missing-dimensions, plus the
  existing deterministic-scoring tests.
- Engine integration (`TestEngine_Run/AdaptiveRun/IncrementalRun`) pass with the
  quality gate wired in.

## Honest status vs. the acceptance criteria

The deterministic machinery for every acceptance criterion is implemented and
unit-tested. The coverage bars (industry >90%, employees >90%, website >95%,
description >90%, completeness >90%) are **properties of live LinkedIn Voyager
output** and can only be measured against authenticated crawls — they cannot be
verified in this environment (mock/headless only). The parser is now built to
extract those fields when present, and the reports quantify the actual coverage
per run so the bars can be checked in a real environment.

**Deferred (needs live data or larger LLM surgery), called out explicitly:**
- **Website enrichment layer (§4 of the request):** the parser exposes the
  fields and provenance (`Source`) to fill, and `ResolveWebsite` handles
  redirects, but the live website-crawl-and-fill integration (fetch the
  company site, extract products/pricing/tech, fill only missing LinkedIn
  fields with `source=website` provenance) is scaffolded, not wired end-to-end.
- **Full signal-extraction rewrite (§6):** the evidence-backed signal *model*
  and reporting exist; replacing the current LLM signal extractor with the
  per-signal evidence-ID pipeline is the remaining step.
