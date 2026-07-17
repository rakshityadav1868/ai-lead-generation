# 13 - Outbound Automation: Mixed-Signal Discovery + LinkedIn Invite/Message Loop

**Status:** Design v2 - ready for implementation
**Owner:** GTM platform
**Depends on:** Clay Public API client (`internal/clay`), signal watcher (`linkedin_signals`), outreach engine (`outreach_messages`), invite ledger (`linkedin_invites`)

---

## 0. The loop (plain-language contract)

This is the behavior the system must exhibit, continuously, while enabled:

1. **Every 14 hours:** source **~50 leads**, distributed across **all five signal kinds** - `job_change`, `hiring`, `competitor_engagement`, `pain_post`, `funding`.
2. **Every 24 hours:** send **10 LinkedIn connection invitations** to the **top-10 ranked leads present at that moment**. Hard ceiling: **never more than 11 invites in any rolling 24h** per LinkedIn account (10 automated + 1 slot of headroom for manual retries).
3. **Drafts are pre-approved by the user.** When a lead is nominated for an invite, their outreach draft is generated (if missing) and waits in the Outreach review queue. The user approves or edits it *before* the accept arrives.
4. **The instant an invite is accepted:** send the **approved** draft - synchronously in the accept handler, no batching, no 5-10 minute wait. If the draft isn't approved yet, hold it and alert the user; the moment they approve, it sends.
5. **Message ceiling:** at most **11 first-messages to distinct people per rolling 24h** per account, mirroring the invite cap.
6. **Repeat forever** while the flags are on. Discovery, invites, accepts, and messages are independent recurring loops sharing one ledger.

Everything below is the engineering of that contract.

---

## 1. Problem & success metrics

### Problem
Today, discovery, qualification, and outreach drafting exist but the loop is not closed:
leads arrive unevenly (mostly one signal kind at a time), nobody sends the LinkedIn
connection request, and accepted connections sit until a human notices. Clay's job ends at
lead delivery (job-change slot only). The outreach engine is ours. No LinkedIn crawling
for discovery - Clay + existing non-crawl signal paths only.

### Success metrics
| Metric | Target |
|---|---|
| Discovery batch completes every 14h per active agent | ≥ 99% of scheduled runs |
| Leads per batch | 50 target, ≥ 40 soft floor; degraded-batch alert below 40 |
| Signal mix per batch | all **five** kinds represented: job_change ≤ 25 (cap), hiring 5-10, remainder split across pain_post / competitor_engagement / funding |
| Invites per daily window | exactly `min(10, queue, 11 − used_in_rolling_24h)` |
| Invites in any rolling 24h per account | **never > 11** (hard gate, enforced in DB transaction) |
| Duplicate invites to same person per account | **0** (unique constraint) |
| Accept → approved message sent | **immediate** - same request as the webhook (seconds); polling fallback ≤ 3 min |
| Messages sent from unapproved drafts | **0** - only `status='approved'` drafts ever send |
| First-messages per rolling 24h per account | **never > 11**, distinct recipients |
| Duplicate first messages per accept | **0** (state-transition gate) |
| Weekly invite volume | ≤ 77/week, under the ~80-100/week community-safe guidance |

### Explicit non-goals
- Clay-based sequencing or Clay credits for sending.
- Voyager/scraping of post likers for **discovery** (existing watcher signal paths stay as-is; no new crawl surface).
- Residential proxies or any ban-evasion tooling as a product feature.
- Guaranteeing LinkedIn TOS compliance. **Automating invites and messages violates LinkedIn's User Agreement (§8.2 prohibits bots/automation) and can lead to account restriction or permanent ban.** We mitigate (conservative caps, kill switch, dry-run, consent) but cannot eliminate this risk, and the product must say so to the user before enabling (see §9).

---

## 2. User journey

1. **Enable.** In Agent Settings, user connects a LinkedIn account (provider auth), reads the automation-risk consent copy, checks the consent box, and toggles **Auto-invite** ON. **Auto-message on accept** is a separate, independent toggle. Both default OFF; **dry-run defaults ON** in production.
2. **See the schedule.** Agent card shows "Next discovery run: in 9h 12m" and "Next invite window: in 4h 30m".
3. **Batch lands (every 14h).** Contacts view fills with ~50 new leads, each with a signal chip (`job_change` / `hiring` / `pain_post` / `competitor_engagement` / `funding`), proof link, photo, company, title, observed-at.
4. **Approve drafts.** The top-10 nominees each get an outreach draft generated at nomination time. The Outreach review queue shows them as `pending_approval`; the user approves/edits them - ideally before invites even go out, always before accepts arrive.
5. **Invite window (every 24h).** The daily send job fires: 10 invites to the current top-10 (fewer if the rolling-24h budget says so). Meter shows **"Invites used 10/11 · capacity frees in 22h 14m"**. In dry-run, rows show `would_send` instead of sending.
6. **Accepts → instant message.** The moment an accept webhook lands, the approved draft sends and the contact moves to `contacted`. If the draft is still `pending_approval`, the contact shows **"Accepted - draft awaiting your approval"** with an alert; approving it sends immediately. Message meter shows "Messages sent 4/11 today".
7. **Activity feed.** Timeline per contact: signal observed → batch → draft approved → queued → invited → accepted → messaged → replied. Workspace counters: leads_by_signal, invites_sent_24h, messages_sent_24h, queue_depth, accepts, failures.
8. **Kill switch.** One click pauses everything for the account (queue freezes, nothing sends); auto-triggered on a provider checkpoint/restriction signal.
9. **Loop.** Steps 3-7 recur indefinitely: 14h discovery cadence, 24h invite cadence, continuous accept handling.

---

## 3. Architecture

```
        ┌────────────────────────────┐        ┌─────────────────────────────┐
        │   Discovery Scheduler 14h   │        │   Invite Scheduler 24h       │
        │  agents.next_run_at claim   │        │  per-account daily window    │
        └──────────────┬─────────────┘        └───────────────┬─────────────┘
                       ▼                                       │
     ┌─────────────────────────────────────┐                   │
     │        Discovery Orchestrator        │                   │
     │  quota split 25 / 5-10 / remainder   │                   │
     │  across all five signal kinds        │                   │
     └──┬───────┬───────┬───────┬───────┬──┘                   │
        ▼       ▼       ▼       ▼       ▼                       │
   ┌────────┐┌───────┐┌───────┐┌──────────┐┌─────────┐          │
   │ Clay   ││Hiring ││ Pain  ││Competitor││ Funding │          │   LeadSource
   │JobChng ││source ││source ││ source   ││ source  │          │   interface
   └───┬────┘└──┬────┘└──┬────┘└────┬─────┘└────┬────┘          │
       └────────┴────┬───┴──────────┴───────────┘               │
                     ▼                                          │
     ┌───────────────────────────────┐                          │
     │  Store: people + signals       │  dedupe by               │
     │  (discovery_batches ledger)    │  linkedin_url_norm       │
     └──────────────┬────────────────┘                          │
                    ▼                                           ▼
     ┌───────────────────────────────┐         ┌────────────────────────────┐
     │  Ranker → top-10 nomination    │────────▶│  Daily Invite Sender        │
     │  + draft generation trigger    │  queued │  sends min(10, 11 − used)   │
     │  (score formula §5.2)          │  rows   │  rolling-24h gate in DB txn │
     └──────────────┬────────────────┘         └──────────────┬─────────────┘
                    ▼                                          ▼
     ┌───────────────────────────────┐         ┌────────────────────────────┐
     │  Outreach drafts               │         │  LinkedInOutbound provider  │
     │  pending_approval → user       │         │  HeyReach | LocalAgent |    │
     │  approves in review UI         │         │  Mock                       │
     └──────────────┬────────────────┘         └──────────────┬─────────────┘
                    │                                          │ webhook / poll
                    │            ┌─────────────────────────────▼──┐
                    │            │  Accept Handler (synchronous)   │
                    │            │  invite → accepted, then        │
                    └───────────▶│  Message Dispatcher:            │
                                 │  approved draft? → send NOW     │
                                 │  unapproved? → hold + alert     │
                                 │  (≤ 11 msgs / rolling 24h)      │
                                 └─────────────────────────────────┘
```

### Component responsibilities

- **Discovery Scheduler (14h).** Reuses the existing agent-sourcing scheduler (`agents.next_run_at`, `leads_sourcing_enabled` from migration 007). Interval moves from hardcoded to `agents.discovery_interval_hours` (default 14). Claims are `UPDATE … WHERE next_run_at <= now() RETURNING id` so concurrent schedulers never double-run an agent. Per-agent start jitter (±20 min, hashed from agent id) staggers 100+ campaigns.
- **Discovery Orchestrator.** Computes slot targets across the **five** signal kinds, fans out to the `LeadSource` implementations concurrently, merges/dedupes/redistributes (§5.1), writes `people` + a `discovery_batches` row. **Clay is called only for the job_change slot**; hiring/pain/competitor/funding come from the existing `linkedin_signals` watcher store, the hiring-jobs path, and the funding-signal path - the orchestrator only *reads* those tables, it does not trigger new crawling.
- **Ranker + draft pre-generation.** After a batch commits, scores every eligible un-invited lead in the campaign (§5.2), nominates the top 10, inserts `linkedin_invites` rows with `status='queued'`, `score`, `rank` - and **triggers outreach draft generation for each nominee that lacks one**, so drafts sit in `pending_approval` for the user to review *before* invites send and long before accepts arrive.
- **Daily Invite Sender (24h).** Fires once per 24h per active LinkedIn account (account-level `next_invite_window_at`, jittered ±30 min so send times aren't robotic). Sends `min(queue_depth, 10, 11 − invites_used_in_rolling_24h)` invites to the current top-10 via the provider. The rolling-24h gate is enforced inside a serialized DB transaction (§5.3) so the ceiling of 11 holds even against manual triggers or concurrent workers.
- **Accept Handler (synchronous, continuous).** Webhook receiver (SaaS provider) is the primary path - the message dispatch runs **in the same request**, so an approved draft sends within seconds of the accept. Polling fallback (local agent / provider without webhooks) runs every **2-3 minutes**; true immediacy requires the webhook path, which is one of the reasons §11.1 recommends a SaaS provider.
- **Message Dispatcher.** Given an accepted invite: load the person's `outreach_messages` draft (channel `linkedin`). **Only `status='approved'` drafts send** - never auto-generated-and-fired. Unapproved/missing drafts are held (§5.4) and the user is alerted; user approval triggers immediate dispatch. Enforces the **11 messages / rolling 24h** cap (§5.5); at-cap sends are held and released the moment capacity frees. Records `provider_message_id`; exactly-once by construction.

### Provider interfaces (modular by design)

```go
// internal/discovery/leadsource.go
type LeadSource interface {
    Kind() string // job_change | hiring | pain_post | competitor_engagement | funding
    // Fetch up to `limit` candidate leads matching the campaign ICP.
    // Must be side-effect free w.r.t. LinkedIn (Clay API or local DB reads only).
    Fetch(ctx context.Context, campaign Campaign, limit int) ([]CandidateLead, error)
}

// internal/linkedin/provider.go
type LinkedInOutbound interface {
    // SendInvite sends a connection request. note may be "".
    // Must be idempotent per idempotencyKey on the provider side where supported.
    SendInvite(ctx context.Context, acct Account, profileURL, note, idempotencyKey string) (InviteResult, error)
    // SendMessage sends a DM to an accepted connection.
    SendMessage(ctx context.Context, acct Account, profileURL, body, idempotencyKey string) (MessageResult, error)
    // CheckAccepts returns invite state changes since cursor (polling path).
    CheckAccepts(ctx context.Context, acct Account, cursor string) ([]AcceptEvent, string, error)
    // Health reports session state: ok | checkpoint | restricted | logged_out.
    Health(ctx context.Context, acct Account) (HealthStatus, error)
}
```

Implementations: `HeyReachProvider`, `LocalAgentProvider`, `MockProvider` (Phase 2 default; records calls, always succeeds, configurable accept simulation).

### Clay usage & quota

- Job-change slot uses Clay Public API people search with `current_role_max_months_since_start_date = 3` (≤ 90 days in role) + ICP title/geo filters.
- **Free/trial plan limits (document and design around):** ~50 results per API search; cumulative per-source caps; searches over the plan window can 400. Production assumes the **Launch plan ("unlimited search")**.
- Strategy: **multiple focused searches over one oversized paginated search.** Split ICP titles into 2-3 title groups, run one search per group with `limit ≤ 50`, merge + dedupe. A 400 on one group degrades that group only, never the batch (§8).
- Quota math: 25 job_change leads/batch × ~1.71 batches/day ≈ 43 Clay-delivered leads/day, but with 2× over-fetch for dedupe/ICP-filter headroom, budget **~100-150 Clay search results/day/campaign**. On free/trial this exhausts fast - dev uses recorded fixtures; production requires Launch plan.

---

## 4. Data model

Extends existing migrations (001, 006, 007, 009). New migration files start at `012`.

### 4.1 `linkedin_accounts` (new) - replaces credentials on `onboarding_states`

Multi-tenant rule: **one LinkedIn account binding per user; never shared across tenants.**
All rate limits, queues, and health are keyed by `account_id`, not campaign, because one
user may run several campaigns against one LinkedIn identity - the 11/24h budgets are shared.

```sql
-- 012_linkedin_accounts.sql
create table linkedin_accounts (
  id                     uuid primary key default gen_random_uuid(),
  user_id                uuid not null references users(id) on delete cascade,
  provider               text not null default 'mock',      -- heyreach | local_agent | mock
  provider_account_ref   text,                              -- HeyReach sender id / agent binding id
  credential_ciphertext  bytea,                             -- local_agent only: encrypted li_at (AES-256-GCM, key from KMS/env)
  status                 text not null default 'active',    -- active | paused | checkpoint | restricted | disabled
  daily_invite_limit     int  not null default 11 check (daily_invite_limit between 1 and 11),
  daily_message_limit    int  not null default 11 check (daily_message_limit between 1 and 11),
  invite_window_size     int  not null default 10 check (invite_window_size between 1 and 10),
  next_invite_window_at  timestamptz,                       -- drives the 24h daily send job
  timezone               text not null default 'UTC',       -- display only; window math is UTC (§11)
  consent_accepted_at    timestamptz,                       -- automation-risk consent; NULL ⇒ nothing may send
  last_health_at         timestamptz,
  health_note            text,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  unique (user_id)                                          -- one binding per tenant user
);
```

Backfill/cleanup in the same migration: copy any `onboarding_states.linkedin_li_at` into
`credential_ciphertext` (encrypted), then **drop** `linkedin_email`, `linkedin_password`,
`linkedin_li_at` from `onboarding_states` (see §9 - plaintext creds must go).

### 4.2 Agent flags & schedule

```sql
-- 013_agent_outbound_flags.sql
alter table agents
  add column discovery_interval_hours          int not null default 14
    check (discovery_interval_hours between 6 and 72),
  add column linkedin_account_id               uuid references linkedin_accounts(id) on delete set null,
  add column linkedin_auto_invite_enabled      boolean not null default false,
  add column linkedin_auto_message_on_accept_enabled boolean not null default false,
  add column linkedin_dry_run                  boolean not null default true,
  add column allow_job_change_overfill         boolean not null default false, -- §5.1 soft-fill +10
  add column invite_note_mode                  text not null default 'empty';  -- empty | templated
```

Flag semantics: discovery runs whenever `leads_sourcing_enabled` (existing). Invites send
only when `linkedin_auto_invite_enabled AND NOT linkedin_dry_run AND account.status='active'
AND account.consent_accepted_at IS NOT NULL`. Auto-message additionally requires
`linkedin_auto_message_on_accept_enabled` **and an `approved` draft** - approval is the
user's gate and is never bypassed. Any missing condition ⇒ the queue still fills (visible
in UI) but nothing leaves the building.

### 4.3 `discovery_batches` (new) - batch ledger

```sql
-- 014_discovery_batches.sql
create table discovery_batches (
  id            uuid primary key default gen_random_uuid(),
  campaign_id   uuid not null references campaigns(id) on delete cascade,
  agent_id      uuid not null references agents(id) on delete cascade,
  status        text not null default 'running',  -- running | complete | degraded | failed
  target_count  int  not null default 50,
  slot_targets  jsonb not null,  -- {"job_change":25,"hiring":8,"pain_post":6,"competitor_engagement":6,"funding":5}
  slot_actuals  jsonb,           -- filled on completion
  leads_created int  not null default 0,
  error         text,
  started_at    timestamptz not null default now(),
  finished_at   timestamptz
);
create index discovery_batches_campaign_idx on discovery_batches (campaign_id, started_at desc);
```

### 4.4 `people` - normalized dedupe key + signal provenance

```sql
-- 015_people_dedupe.sql
alter table people
  add column linkedin_url_norm text
    generated always as (lower(regexp_replace(coalesce(linkedin_url,''), '[?#].*$|/+$', '', 'g'))) stored,
  add column signal_kind   text,          -- primary signal that sourced this person (one of the five kinds)
  add column signal_proof_url text,
  add column signal_snippet   text,
  add column signal_observed_at timestamptz,
  add column photo_url     text;          -- exists via 010 in some envs; guard with IF NOT EXISTS
create unique index people_campaign_linkedin_uidx
  on people (campaign_id, linkedin_url_norm) where linkedin_url_norm <> '';
```

Insert path uses `ON CONFLICT (campaign_id, linkedin_url_norm) DO NOTHING` - the
**never-double-insert** guarantee is a constraint, not application logic. People without a
LinkedIn URL fall back to the existing `(company_id, person_key)` uniqueness.

### 4.5 `linkedin_invites` - extend the existing ledger (migration 006)

```sql
-- 016_linkedin_invites_v2.sql
alter table linkedin_invites
  add column account_id          uuid references linkedin_accounts(id),
  add column batch_id            uuid references discovery_batches(id),
  add column score               numeric(6,2),
  add column rank                int,
  add column note_text           text,               -- "" ⇒ blank invite
  add column dry_run             boolean not null default false,
  add column idempotency_key     text,               -- sha256(account_id || linkedin_url_norm)
  add column provider            text,
  add column provider_invite_id  text,
  add column provider_response   jsonb,
  add column accepted_at         timestamptz,
  add column withdrawn_at        timestamptz;
-- statuses now: queued | sent | accepted | failed | skipped | withdrawn | expired

-- Account-level idempotency: same human never invited twice by the same account,
-- even across campaigns. Wider than 006's (campaign_id, person_id).
create unique index linkedin_invites_account_person_uidx
  on linkedin_invites (account_id, idempotency_key)
  where account_id is not null and status <> 'failed';

-- Rolling-24h budget query
create index linkedin_invites_account_sent_idx
  on linkedin_invites (account_id, sent_at)
  where status in ('sent','accepted','withdrawn','expired');
```

**Quota table decision:** no separate `linkedin_invite_quota` counter table. A true rolling
window is a single index-backed query over the ledger
(`SELECT count(*) FROM linkedin_invites WHERE account_id=$1 AND sent_at > now() - interval '24 hours' AND status IN ('sent','accepted','withdrawn','expired')`)
- at ≤ 11 rows/day/account this is microseconds, cannot drift from the ledger, and needs no
reset job. A counter table adds a second source of truth and a fixed-window boundary bug
(21 invites in 2 hours straddling a reset). The ledger **is** the quota. The same pattern
gates messages (§4.6). The existing `linkedin_weekly_invite_limit` (≤ 150) on
`onboarding_states` stays as a secondary weekly ceiling; 11/24h is the binding constraint
(11 × 7 = 77 < 150).

### 4.6 `outreach_messages` - accept linkage, exactly-once send, message-rate gate

```sql
-- 017_outreach_invite_link.sql
alter table outreach_messages
  add column invite_id            uuid references linkedin_invites(id),
  add column account_id           uuid references linkedin_accounts(id),
  add column provider_message_id  text,
  add column auto_sent            boolean not null default false,
  add column held_reason          text,     -- awaiting_approval | rate_cap | NULL
  add column send_attempts        int not null default 0;
-- One first-message per accepted invite - DB-level exactly-once anchor.
create unique index outreach_first_message_per_invite_uidx
  on outreach_messages (invite_id) where invite_id is not null;
-- Rolling-24h message budget query (mirror of the invite gate)
create index outreach_messages_account_sent_idx
  on outreach_messages (account_id, sent_at)
  where auto_sent and sent_at is not null;
```

Existing statuses (`pending_approval | approved | rejected | sent | replied`) are kept
unchanged - **approval remains the user's action**, via the existing review UI /
`cmd/outreach -approve`. `held_reason` marks an *approved* (or awaiting-approval) message
whose accepted invite is waiting on the user or on rate capacity.

### 4.7 `linkedin_events` (new) - audit log + webhook dedupe

```sql
-- 018_linkedin_events.sql
create table linkedin_events (
  id          uuid primary key default gen_random_uuid(),
  account_id  uuid references linkedin_accounts(id) on delete set null,
  campaign_id uuid,
  event_kind  text not null,   -- invite_sent | invite_failed | accept | message_sent | message_held |
                               -- checkpoint | kill_switch | flag_changed | consent_given | dry_run_send
  dedupe_key  text,            -- provider webhook event id; unique ⇒ retries are no-ops
  payload     jsonb not null default '{}',   -- NEVER contains cookies/credentials (§9)
  created_at  timestamptz not null default now(),
  unique (dedupe_key)
);
create index linkedin_events_account_idx on linkedin_events (account_id, created_at desc);
```

Retention: 180 days hot, then archived to cold storage (compliance evidence if an account
is restricted and the user disputes what the system did).

---

## 5. Algorithms

### 5.1 Quota split & redistribution (discovery, five signal kinds)

Constants: `TARGET=50`, `FLOOR=40`. Base slots follow the signal-priority culture
(job_change > hiring > competitor_engagement > pain_post > funding):

| Slot | Target | Source |
|---|---|---|
| job_change | **25** (hard cap; +10 only with override) | Clay Public API |
| hiring | **8** (clamped to 5-10) | Existing hiring jobs/watcher path |
| competitor_engagement | **6** | `linkedin_signals` watcher store |
| pain_post | **6** | `linkedin_signals` watcher store |
| funding | **5** | Existing funding-signal path |

```
func planBatch(campaign) BatchPlan:
  slots = {job_change: 25, hiring: 8, competitor_engagement: 6, pain_post: 6, funding: 5}

  // Fetch with 2x headroom: dedupe + ICP filtering will discard candidates.
  for kind, target in slots (concurrently):
    raw[kind] = source(kind).Fetch(campaign, limit = 2*target)   // Clay: split into ≤50-result searches
    cand[kind] = filter(raw[kind], icpTitleMatch && hasRequiredFields)
                 |> dedupeByLinkedInURLNorm(withinBatch && againstCampaignPeople)

  // First pass: take up to target from each slot.
  for kind: take[kind] = min(len(cand[kind]), slots[kind]); surplus[kind] = len(cand[kind]) - take[kind]

  deficit = TARGET - sum(take)

  // Redistribution order: pain → competitor → funding → hiring (cap 10) → job_change
  // (cap 25; cap 35 only when agents.allow_job_change_overfill).
  // Never dump the deficit into job_change first - mix diversity is the point.
  fillOrder = [
    (pain_post,              ∞),
    (competitor_engagement,  ∞),
    (funding,                ∞),
    (hiring,                 10),
    (job_change,             allow_job_change_overfill ? 35 : 25),
  ]
  for (kind, cap) in fillOrder while deficit > 0:
    extra = min(deficit, surplus[kind], cap - take[kind])
    take[kind] += extra; deficit -= extra

  total = sum(take)
  status = total >= FLOOR ? "complete" : "degraded"
  // degraded ⇒ finish the batch with what we have, record slot_actuals, raise alert.
  insert people rows (ON CONFLICT DO NOTHING), write discovery_batches row.
```

Worked example (the "hiring returns 3" case): candidates after filtering =
`{job_change: 31, hiring: 3, competitor_engagement: 9, pain_post: 11, funding: 4}`.
First pass takes `25/3/6/6/4` = 44, deficit 6. Fill order: pain surplus 5 → take 5;
competitor surplus 3 → take 1 → final `25/3/7/11/4` = **50**. Job_change never exceeds 25
even though 6 surplus exists there.

ICP title enforcement: each campaign's ICP defines title groups (from `lead_search_plans`);
a sales-ICP campaign filters to revenue-org titles so CTO-heavy Clay results are discarded
at the `filter` step, not down-ranked later.

### 5.2 Ranking formula (invite nomination)

Hard gates (exclusion, not scoring): must have `linkedin_url`; no existing
`linkedin_invites` row for `(account_id, idempotency_key)` in any non-failed status;
`people.status` not in `contacted|replied|meeting_booked`; `icp_match` passed at ingest.

Score ∈ [0, 100]:

```
score = 40 * signalWeight            // job_change 1.0 | hiring 0.75 | competitor_engagement 0.5
                                     // | pain_post 0.4 | funding 0.3
      + 25 * recency                 // recency = clamp01(1 - days_since/30)
                                     //   job_change uses days since role start (≤90d ⇒ ≥ 0)
                                     //   others use days since signal observed_at
      + 20 * titleMatch              // 1.0 exact ICP title, 0.5 adjacent/fuzzy ICP title, 0 gated out
      + 10 * companyFit              // 0.6 size band match + 0.4 industry match (from campaign ICP)
      +  5 * proofQuality            // 1.0 has proof URL + snippet, 0.5 one of them, 0 none
tiebreak: observed_at DESC, then person id (stable).
```

After each discovery batch, the ranker scores **all eligible un-invited leads in the
campaign** (not just the new batch - see re-rank decision §11.3), nominates the top 10, and
upserts them as `linkedin_invites(status='queued', score, rank, batch_id)`. Previously
queued rows that fall out of the top 10 stay `queued` and compete again next window.

**Draft pre-generation:** nomination immediately triggers outreach draft generation for any
nominee without a `linkedin`-channel draft. Drafts land as `pending_approval` in the
existing review flow. This is what makes "send the instant they accept" compatible with
"the user approves every message": the approval happens during the invite-to-accept gap
(typically hours to days), not in the hot path.

### 5.3 Daily invite window + rolling 24h gate (the gate that must never leak)

Cadence: the **Daily Invite Sender** fires once per 24h per account
(`linkedin_accounts.next_invite_window_at`, claimed with `UPDATE … WHERE next_invite_window_at <= now() RETURNING id`,
then advanced +24h ± 30 min jitter). It sends to the top-10 present *at that moment*.
The rolling gate below also protects against manual triggers, retries, and bugs - the
ceiling of 11 holds no matter who calls send.

```
func runInviteWindow(account) int:
  BEGIN;
  SELECT pg_advisory_xact_lock(hashtext('li_invites:' || account.id));   -- serialize per account
  used = SELECT count(*) FROM linkedin_invites
         WHERE account_id = $1 AND sent_at > now() - interval '24 hours'
           AND status IN ('sent','accepted','withdrawn','expired');
  budget = min(account.daily_invite_limit, 11) - used;                    -- 11 is the hard ceiling
  if budget <= 0: COMMIT; return 0

  windowSize = min(budget, account.invite_window_size)   -- default 10 per daily window
  rows = SELECT * FROM linkedin_invites
         WHERE account_id = $1 AND status = 'queued'
         ORDER BY score DESC, created_at ASC
         LIMIT windowSize
         FOR UPDATE SKIP LOCKED;

  for row in rows:
    if dryRun: mark row provider_response={"dry_run":true}; emit dry_run_send event; continue
    // Optimistically claim BEFORE the network call: a crash after send but before
    // commit must not allow a resend. Claim, commit, then call provider, then finalize.
    UPDATE linkedin_invites SET status='sent', sent_at=now(), provider=$p WHERE id=row.id AND status='queued';
  COMMIT;

  for row in claimed:                        -- outside the txn: network I/O
    res = provider.SendInvite(acct, row.linkedin_url, note(row), row.idempotency_key)
    if res.ok:   UPDATE … SET provider_invite_id=res.id, provider_response=res.raw WHERE id=row.id
    else:        UPDATE … SET status='failed', error=res.err WHERE id=row.id   -- failed rows do NOT
                                                                               -- refund the 24h budget (safety-first)
    if res.checkpoint: killSwitch(account, 'checkpoint')                       -- §8
```

Design choices, stated explicitly:
- **10 per window, 11 as ceiling.** The daily job sends 10; the extra 1 is headroom for an
  operator-triggered retry without breaching the rolling cap. `daily_invite_limit` can be
  lowered per account, never raised past 11 (CHECK constraint).
- **Claim-then-send** means a crash between claim and provider call wastes one budget slot
  but can never double-send. Wasting a slot is acceptable; a duplicate invite is not.
- **Failed sends still consume budget** for the window (the provider may have partially
  acted). They re-enter as fresh `queued` rows only via explicit operator retry.
- Advisory lock per account serializes concurrent callers; `SKIP LOCKED` keeps other
  accounts' queues flowing.
- Window is **UTC rolling** - see §11.4 for why timezone is a display-only concern.

Pacing math (design intent, verifiable in the dashboard):
- Discovery: every 14h ⇒ 12/7 ≈ **1.71 batches/day** ⇒ ~**85 leads/day**, ~600/week per campaign.
- Nominations: up to 10/batch ⇒ ~17/day nominated vs **10/day sent** ⇒ the standing queue
  self-limits because re-ranking each window (§11.3) keeps it a *current top-10*, not a
  growing FIFO backlog - stale low-scorers age out via the recency term and a 14-day expiry.
- Invites: 10/day, ceiling 11/rolling-24h ⇒ ≤ **70-77/week**, inside the ~80-100/week guidance with margin.
- Accepts at a typical 25-35% ⇒ **18-25 first messages/week** per account - comfortably
  under the 11/day message cap; the cap exists for burst days (many accepts landing at once).

### 5.4 Instant, approved-only, exactly-once message on accept

The accept handler runs the dispatch **synchronously** - webhook request → invite flipped →
message sent, in one call path. No queue hop, no polling delay.

```
func onAccept(event):                       -- webhook (primary) or 2-3 min poller (fallback)
  INSERT INTO linkedin_events(dedupe_key=event.id, …) ON CONFLICT DO NOTHING;
  if conflict: return                        -- webhook retry / duplicate poll ⇒ no-op

  invite = UPDATE linkedin_invites SET status='accepted', accepted_at=now()
           WHERE provider_invite_id = event.inviteRef AND status = 'sent'
           RETURNING *;
  if invite is null: return                  -- already accepted (idempotent) or unknown

  dispatchMessage(invite)                    -- synchronous: the accept and the send share a request

func dispatchMessage(invite):
  if not agent.linkedin_auto_message_on_accept_enabled: emit activity; return

  draft = SELECT * FROM outreach_messages
          WHERE person_id=invite.person_id AND channel='linkedin'
          ORDER BY created_at DESC LIMIT 1;

  if draft is null:
    generateDraft(person) → status='pending_approval'      -- created, NEVER auto-sent
    alert user 'accepted_awaiting_approval'; set held_reason='awaiting_approval'; return
  if draft.status != 'approved':
    alert user 'accepted_awaiting_approval'; set held_reason='awaiting_approval'; return
    -- when the user approves (existing review UI / cmd/outreach -approve), the approval
    -- handler calls dispatchMessage(invite) again → sends immediately.

  // Message-rate gate (§5.5): mirror of the invite gate.
  if messagesUsedInRolling24h(invite.account_id) >= min(account.daily_message_limit, 11):
    set held_reason='rate_cap'; emit message_held; return   -- capacity-release sweeper resends

  // Exactly-once anchor: unique index on outreach_messages.invite_id.
  UPDATE outreach_messages SET invite_id=invite.id, account_id=invite.account_id
    WHERE id=draft.id AND invite_id IS NULL;
  if 0 rows: return                          -- another worker won the race

  claimed = UPDATE outreach_messages SET status='sent', held_reason=NULL, …
            WHERE id=draft.id AND status='approved' RETURNING id;
  if claimed: res = provider.SendMessage(acct, url, draft.linkedin_message, key=invite.id)
              UPDATE … SET provider_message_id=res.id, sent_at=now(), auto_sent=true
```

Three re-entry points call `dispatchMessage`, all idempotent by the same anchors:
1. **Accept event** (webhook/poller) - the normal instant path.
2. **User approves a draft** whose invite is already `accepted` - sends the moment they click approve.
3. **Capacity-release sweeper** (every 5 min) - resends `held_reason='rate_cap'` rows when the rolling message window frees, oldest accept first.

Send failures leave the row claimed (`status='sent'` with `provider_message_id IS NULL` +
error recorded) for operator retry - biased against double-sending, same as invites.

### 5.5 Rolling 24h message gate

Identical pattern to §5.3, over `outreach_messages`:

```sql
SELECT count(*) FROM outreach_messages
WHERE account_id = $1 AND auto_sent AND sent_at > now() - interval '24 hours';
```

Ceiling `min(daily_message_limit, 11)`, distinct recipients guaranteed by the
one-first-message-per-invite unique index (a recipient can't consume two slots). Enforced
under the same per-account advisory lock family (`'li_msgs:' || account.id`) so a burst of
simultaneous accepts can't leak past 11. Expected load (18-25 accepts/week) means the cap
binds rarely - it's a circuit breaker for burst days, not a scheduler.

---

## 6. API contracts

All internal job endpoints require the internal service token (`Authorization: Bearer <INTERNAL_JOB_TOKEN>`); admin endpoints require an authenticated workspace owner session.

### `POST /v1/discovery/run-mixed` (internal - 14h scheduler)
```json
// req
{ "agent_id": "uuid", "force": false }
// 200
{ "batch_id": "uuid", "status": "complete|degraded",
  "slot_targets": {"job_change":25,"hiring":8,"competitor_engagement":6,"pain_post":6,"funding":5},
  "slot_actuals": {"job_change":25,"hiring":3,"competitor_engagement":7,"pain_post":11,"funding":4},
  "leads_created": 50, "duplicates_skipped": 12, "nominated": 10, "drafts_generated": 7 }
// 409 batch already running for agent; 429 clay quota exhausted (partial batch recorded)
```

### `POST /v1/linkedin/invites/run-window` (internal - 24h daily send job)
```json
// req
{ "account_id": "uuid" }
// 200
{ "window_used_before": 1, "budget": 10, "attempted": 10, "sent": 9, "failed": 1,
  "dry_run": false, "queue_depth_after": 6, "capacity_frees_at": "2026-07-17T04:12:00Z",
  "next_window_at": "2026-07-17T09:30:00Z" }
```

### `POST /v1/linkedin/webhooks/accept` (public, provider-signed) - **message sends inside this request**
```json
// req (HeyReach-shaped; provider adapter normalizes)
{ "event_id": "evt_...", "type": "connection_accepted",
  "account_ref": "...", "profile_url": "...", "invite_ref": "...", "occurred_at": "..." }
// 200 always (idempotent); body reports what dispatch did:
{ "result": "message_sent|held_awaiting_approval|held_rate_cap|flag_off|duplicate_event" }
// signature failure ⇒ 401; unknown invite_ref ⇒ 200 + logged
```
Polling fallback: the accept watcher job (every 2-3 min) calls
`provider.CheckAccepts(acct, cursor)` and feeds the same `onAccept` path - webhook and
poller are two transports into one handler.

### `POST /v1/linkedin/messages/dispatch` (internal - approval hook, capacity sweeper, manual retry)
```json
// req
{ "invite_id": "uuid" }
// 200
{ "outreach_message_id": "uuid",
  "result": "sent|already_sent|held_awaiting_approval|held_rate_cap|flag_off" }
```

### `POST /v1/outreach/{id}/approve` (user session - existing approval flow, one addition)
Approving a draft whose linked invite is already `accepted` triggers
`/v1/linkedin/messages/dispatch` synchronously - the user's approval click is the send.

### Admin
```
PATCH /v1/agents/{id}/outbound-flags
  { "linkedin_auto_invite_enabled": true, "linkedin_auto_message_on_accept_enabled": false,
    "linkedin_dry_run": true, "invite_note_mode": "empty", "allow_job_change_overfill": false }
  // enabling any send flag 412s unless linkedin_accounts.consent_accepted_at is set

POST  /v1/linkedin/accounts/{id}/kill-switch        { "reason": "user_request" }   // pauses account, freezes queue
POST  /v1/linkedin/accounts/{id}/consent            { "accepted": true }           // records consent copy version + timestamp
GET   /v1/linkedin/accounts/{id}/meter
  → { "invites": {"used_24h": 10, "limit": 11, "frees_at": "..."},
      "messages": {"used_24h": 3, "limit": 11, "frees_at": "..."},
      "next_invite_window_at": "..." }
GET   /v1/metrics/outbound?campaign_id=…            → counters in §7
```

---

## 7. UI requirements

**Agent settings (per campaign):**
- LinkedIn account connect card (provider auth status, health badge, disconnect).
- Consent gate: risk copy (§9.3) + checkbox - send toggles disabled until accepted.
- Toggles: `Auto-invite`, `Auto-message on accept` (independent), `Dry-run` (default ON, amber banner while ON), invite-note mode (Empty / Templated with preview).
- Schedule rows: "Discovery every 14h - next run in 9h 12m" + Run now; "Invite window every 24h - next in 4h 30m".
- Kill switch button, always visible when any automation is ON.

**Meters (header of Contacts/Outreach):**
`Invites 10/11 · frees in 22h 14m` and `Messages 3/11 · frees in 6h 40m` - "frees" time =
`oldest_sent_in_window + 24h` (rolling window has no reset; the tooltip explains this).
Turns red + "Paused" on checkpoint.

**Contacts list:** signal chip per lead (`job_change` blue / `hiring` green / `pain_post` amber / `competitor_engagement` purple / `funding` teal) with proof-URL popover; invite status pill (`queued · rank #4` / `sent 2h ago` / `accepted` / `failed`); message status pill including **`accepted - awaiting your approval`** (amber, links straight to the draft review) and `held - daily cap` states; photo (Clay image, unavatar fallback).

**Outreach review queue:** nominees' drafts appear as `pending_approval` at nomination time (before invites send). A prominent strip pins drafts whose invite is **already accepted** - approving one sends it immediately, and the button says so ("Approve & send now").

**Activity timeline (per contact + workspace feed):** signal observed → entered batch #N → draft generated → draft approved → nominated (score 82, rank 3) → invite sent (dry-run flagged distinctly) → accepted → message sent (Δt from accept shown) → replied.

**Dashboard counters:** `leads_by_signal` (five kinds, stacked per batch), `invites_sent_24h`, `messages_sent_24h`, `queue_depth`, `accept_rate`, `held_awaiting_approval`, `failures_by_kind`, `clay_results_consumed_today`, `median accept→message latency`, last 10 batches with slot target-vs-actual.

---

## 8. Failure modes & handling

| # | Failure | Detection | Handling |
|---|---|---|---|
| 8.1 | **Clay 400 / plan limit ~50 per search** | HTTP 400/429 from Clay | Never paginate past plan limits: pre-split into ≤50-result focused searches. A failed title-group search degrades only that group; orchestrator proceeds with other groups + other slots. Batch marked `degraded` if < 40 total. |
| 8.2 | **Clay auth failure / quota exhausted** | 401/402/429 | Job_change slot returns 0; redistribution (§5.1) fills from pain/competitor/funding/hiring; batch records `slot_actuals.job_change=0` + alert `clay_auth_failed`. Discovery never crashes on a single source. |
| 8.3 | **LinkedIn rate limit / checkpoint / challenge** | Provider error class or `Health()` ≠ ok | **Kill switch:** account.status → `checkpoint`, queue frozen (rows stay `queued`), all send paths skip the account, user alerted (email + in-app). Manual re-enable only, after the user resolves the checkpoint in a real browser. No automatic retry-through-checkpoint, ever. |
| 8.4 | **Accept but draft not approved (or missing)** | Dispatch finds no `approved` draft | **Hold + alert, never auto-send.** Missing draft ⇒ generate one into `pending_approval` (generation failure ⇒ alert only). Contact shows "accepted - awaiting your approval"; the user's approval click dispatches immediately. Escalating reminder if still unapproved after 24h - an accepted invite left silent for days wastes the connection. |
| 8.5 | **Burst of accepts hits the 11/24h message cap** | Gate in §5.5 | Excess sends get `held_reason='rate_cap'`; capacity sweeper (5 min) releases them oldest-accept-first as the rolling window frees. User sees "held - daily cap" pills. |
| 8.6 | **Duplicate accepts / webhook retries** | `linkedin_events.dedupe_key` unique conflict; invite status guard `WHERE status='sent'` | Both layers make retries no-ops (§5.4). |
| 8.7 | **Crash between claim and provider send** | Row `status='sent'` with `provider_invite_id/provider_message_id IS NULL` older than 10 min | Sweeper marks `failed` (budget already consumed, not refunded). Never auto-resend - the provider may have delivered. Operator can requeue explicitly. |
| 8.8 | **Provider timeout (result unknown)** | Network timeout on SendInvite/SendMessage | Same as 8.7: treat as sent-unknown → `failed` after sweep, no auto-retry. Idempotency key lets providers that support it dedupe a manual retry. |
| 8.9 | **Batch overrun (previous 14h run still going)** | `discovery_batches.status='running'` for agent | New run 409s; scheduler pushes `next_run_at` +1h; alert if a batch runs > 2h. |
| 8.10 | **Soft floor miss (< 40 leads)** | slot_actuals sum | Batch `degraded`, alert with per-slot diagnosis (which sources dried up); invites still proceed with what exists. |
| 8.11 | **Two workers process one account** | - | Prevented structurally: per-account advisory locks (`li_invites:` / `li_msgs:`) + `FOR UPDATE SKIP LOCKED` (§5.3, §5.5). |

---

## 9. Security & compliance

1. **Credentials.** Preferred path is SaaS provider tokens (HeyReach API key per workspace; LinkedIn session lives on the provider). Local-agent path stores only the `li_at` cookie, encrypted AES-256-GCM with a key from env/KMS (`credential_ciphertext`), decrypted just-in-time in the agent process. **Never** plaintext passwords in the DB - migration 012 drops `onboarding_states.linkedin_email/linkedin_password/linkedin_li_at` after encrypted backfill. ⚠️ **Existing remediation item:** a LinkedIn cookie exists in git history (and `cookies.txt` sits in the repo root) - rotate that session (log out everywhere / change password), purge with `git filter-repo`, and add `cookies.txt` to `.gitignore` as part of Phase 0.
2. **Logging.** `li_at`, provider tokens, and Set-Cookie headers are in the log-scrubber denylist; `linkedin_events.payload` is schema-validated to exclude credential fields. Provider raw responses are stored only after redaction.
3. **Consent copy** (shown before enabling any send flag, version-stamped in `consent_accepted_at` + event):
   > "Automated connection requests and messages are **against LinkedIn's User Agreement** and can result in temporary restrictions or **permanent loss of your LinkedIn account**. This tool limits volume (max 11 invites and 11 messages per 24h) and lets you pause instantly, but **no volume is guaranteed safe**. You are enabling this for your own account at your own risk."
4. **Conservative defaults.** All send flags OFF and dry-run ON in production until the user flips them. Every message requires the user's explicit draft approval. Kill switch reachable from every automation surface and auto-triggered on checkpoint.
5. **Multi-tenancy.** `linkedin_accounts.unique(user_id)`; every provider call carries exactly one account binding; sessions/tokens are never pooled or shared across tenants. Local agents are per-tenant processes.
6. **Audit.** Every state change that touches LinkedIn (send, accept, hold, flag flip, consent, kill switch, dry-run "send") lands in `linkedin_events`; 180-day hot retention (§4.7).

---

## 10. Phased PR plan

Each phase ships independently and is dark until its flag is on.

**Phase 0 - Rails, no sends** (migrations 012-018; `internal/linkedin/` package skeleton)
Flags on agents; `linkedin_accounts` with encrypted creds + drop plaintext columns; `discovery_batches`; invite-ledger v2 columns; `outreach_messages` linkage columns; `linkedin_events`; dry-run queue worker that claims and logs `dry_run_send` events; consent endpoint + copy; cookie-rotation/git-history purge chore. *Exit: flags visible in UI, dry-run rows appear, zero provider calls.*

**Phase 1 - 14h mixed discovery, five signals** (`internal/discovery/orchestrator.go`, `LeadSource` impls)
`LeadSource` interface; `ClayJobChangeSource` (focused ≤50-result searches, `current_role_max_months_since_start_date=3`), `HiringSource` / `PainPostSource` / `CompetitorSource` / `FundingSource` reading `linkedin_signals` + existing signal paths; quota split + redistribution (§5.1); `linkedin_url_norm` dedupe; `POST /v1/discovery/run-mixed`; scheduler interval → `discovery_interval_hours`; Contacts signal chips + batch view. *Exit: every 14h, ~50 leads with correct five-way slot split in staging; degraded-batch alert works.*

**Phase 2 - Ranking + draft pre-generation + daily invite window (Mock provider)**
Ranker (§5.2) + nomination writes + draft generation trigger into the existing `pending_approval` review flow; Daily Invite Sender with rolling-window gate + advisory lock (§5.3); `MockProvider`; invite meter + queue UI + "Approve & send now" strip. *Exit: with mock, each 24h window "sends" exactly `min(10, 11−used)` under concurrent triggers; nominees always have a reviewable draft; unique-constraint tests green.*

**Phase 3 - Real provider** (recommendation: **HeyReach-class SaaS first** - see §11.1)
`HeyReachProvider` (send invite, send message, health, webhook adapter); account connect flow; checkpoint → kill switch; `LocalAgentProvider` behind a build/config flag for self-hosted dev only. *Exit: real invites to a test account, capped and audited; checkpoint drill freezes the queue.*

**Phase 4 - Accept detection + instant approved-only messaging**
Webhook endpoint with **in-request dispatch** (signature verify + `dedupe_key`); 2-3 min polling fallback via `CheckAccepts` for local agent; message dispatcher with exactly-once anchor, approved-only rule, hold states, approval-click dispatch hook, 11/24h message gate + capacity sweeper (§5.4-5.5); outreach UI hold/approve-and-send states. *Exit: accept → approved draft delivered in seconds (webhook) / ≤ 3 min (poller); unapproved draft holds then sends on approval click; replayed webhooks and double polls send nothing; 15 simultaneous accepts respect the 11 cap.*

**Phase 5 - Observability + backpressure**
Dashboard counters (§7); alerts (degraded batch, checkpoint, accepted-awaiting-approval > 24h, sweep-failed sends, Clay quota); queue-depth backpressure (if queue_depth > 30, discovery still runs but nomination pauses - leads keep landing, queue stops inflating); load-test 100 staggered campaigns. *Exit: dashboard live; alert runbook written.*

---

## 11. Open decisions (recommendation for each)

1. **HeyReach-class SaaS vs local agent for sending.** → **SaaS (HeyReach-class) for production; local agent only for self-hosted dev.** SaaS gives webhook accept detection (required for the "send instantly on accept" contract - polling can only get within 2-3 min), provider-managed session hygiene, per-seat isolation, and - critically - **we never take custody of LinkedIn credentials** for tenants. Costs ~$79/seat/month and adds a vendor dependency; accepted. The local agent path (already sketched in `docs/local-agent-arc.md`) stays behind the `LinkedInOutbound` interface so nothing above the provider layer cares.
2. **Invite note: empty vs personalized.** → **Default empty (`invite_note_mode='empty'`).** Blank invites show equal-or-better accept rates in most published tests, remove a per-invite template failure mode, and read less bot-like. Templated mode ships too (short, ≤ 200 chars, signal-referencing) as an opt-in - both modes are first-class in the ledger (`note_text`).
3. **Re-rank each window vs FIFO queue.** → **Re-rank each window.** The recency term (§5.2) decays stale leads naturally, so the queue behaves as a standing "current top 10" - matching the requirement "top 10 leads that are present at the time" - instead of a backlog that sends month-old signals. Rows keep `created_at` so starvation is visible; a lead queued > 14 days is auto-expired (`status='expired'`).
4. **Timezone for the 24h window.** → **UTC, and moot by construction:** a *rolling* 24h window has no midnight boundary, so timezone only affects display. Store/compute in UTC; render "frees in 14h 02m" relative, with `linkedin_accounts.timezone` used purely for timestamp display. The daily invite window time-of-day drifts ±30 min by design (jitter).
5. **Can job_change exceed 25 when other sources are empty?** → **Yes, soft fill to at most +10 (cap 35), only when `allow_job_change_overfill` is explicitly enabled per agent** - default OFF. Rationale: the 25 cap protects mix diversity (the point of this design); an operator-visible flag beats a silent override, and +10 keeps job_change ≤ 70% of a batch even in the worst case.

---

## 12. Test plan

**Unit** (`internal/discovery`, `internal/linkedin`)
- Quota split (five slots): full sources ⇒ 25/8/6/6/5; hiring=3 ⇒ deficit fills pain→competitor→funding first (worked example §5.1); pain=competitor=funding=0 ⇒ hiring fills to 10, job_change stays 25, batch=35 ⇒ `degraded`; overfill flag ⇒ job_change up to 35, never 36.
- Ranking: signal-priority ordering across all five kinds; recency decay at 0/15/30/45 days; role-start vs observed_at source per kind; hard gates exclude invited/contacted/URL-less people; stable tiebreak.
- Invite gate: 11 sent in window ⇒ budget 0; 1 sent ⇒ budget 10 and windowSize 10; invites at now−23h59m count, now−24h01m don't; failed sends consume budget; manual trigger right after a window ⇒ sends ≤ 1 (the headroom slot), never breaches 11.
- Message gate: 11 auto-sent in window ⇒ dispatch holds with `rate_cap`; sweeper releases oldest-accept-first as window frees; distinct-recipient invariant (unique invite_id ⇒ one slot per person).
- Approved-only: `pending_approval` draft ⇒ hold + alert, zero provider calls; approval hook dispatches; missing draft ⇒ generated as `pending_approval`, not sent.
- Idempotency: second insert with same `(account_id, idempotency_key)` rejected; `onAccept` replay with same dedupe_key is a no-op; message claim race - two concurrent claims, exactly one wins (unique invite_id index).
- URL normalization: trailing slash, query params, case, `linkedin.com/in/x?trk=…` all collapse to one key.

**Integration** (mock Clay HTTP fixtures + `MockProvider`, real Postgres)
- Full 14h job: scheduler claim → orchestrator → 50 people rows across five chips → 10 `queued` invites → 10 drafts in `pending_approval`; re-run immediately ⇒ 409 + zero new people.
- Clay 400 on one title group ⇒ batch completes from remaining groups/slots, `degraded` only if < 40.
- Daily window under concurrency: two simultaneous window triggers, one account ⇒ total sends = budget exactly (advisory-lock test).
- **Instant send:** accept webhook with pre-approved draft ⇒ message sent inside the webhook request (assert provider called before webhook 200 returns); webhook delivered 3× ⇒ still one message.
- **Approval-click send:** accept with unapproved draft ⇒ held; approve via API ⇒ sent within the approval request; approve again ⇒ no second send.
- 15 accepts in one minute ⇒ 11 sent, 4 held `rate_cap`, sweeper drains them across the next window.
- Checkpoint response from provider ⇒ account frozen, subsequent invite windows and dispatches no-op, event logged.
- Dry-run end-to-end: full pipeline, zero provider calls, `dry_run_send` events present.

**Load / soak**
- 100 campaigns, jittered schedules (14h discovery + 24h invite windows): assert no thundering herd on Clay (spread ≥ 40 min), scheduler claims never double-fire, DB CPU stable.
- 7-day soak with mock accept simulation (30% accept, random 1-72h delay, drafts auto-approved by test harness after random 0-12h): invites ≤ 77/week and messages ≤ 11/day per account, messages = accepts exactly (once approved), queue depth bounded by backpressure, median accept→send latency < 5s on webhook path.

---

*Naming stays aligned with the existing domain: `job_change`, `hiring`, `competitor_engagement`, `pain_post`, `funding`, `people`, `linkedin_signals`, `linkedin_invites`, `outreach_messages`, warm-lead statuses on `people.status`.*
