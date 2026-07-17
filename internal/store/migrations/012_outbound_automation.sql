-- 012_outbound_automation.sql - Fully automated outbound loop.
--
-- Loop contract:
--   * every 14h a mixed discovery batch lands ~50 leads (25 job_change via Clay,
--     5-10 hiring, remainder pain_post + competitor_engagement from the Watcher);
--   * every 24h the top-10 ranked uninvited leads get a connection invitation,
--     hard-capped at 11 invites per rolling 24h per account;
--   * an accepted invite waits a humanized 5-10 minutes, then the USER-APPROVED
--     outreach draft is sent exactly once, capped at 11 messages per rolling 24h.
--
-- All send switches default OFF and dry-run ON: nothing touches LinkedIn until
-- the user explicitly enables it.

-- Agent-level automation switches + the 24h invite-window schedule.
alter table agents
  add column if not exists linkedin_auto_invite_enabled boolean not null default false,
  add column if not exists linkedin_auto_message_on_accept_enabled boolean not null default false,
  add column if not exists linkedin_dry_run boolean not null default true,
  add column if not exists next_invite_window_at timestamptz;

-- Batch ledger: one row per 14h mixed discovery run (slot targets vs actuals).
create table if not exists discovery_batches (
  id            uuid primary key default gen_random_uuid(),
  campaign_id   uuid not null references campaigns(id) on delete cascade,
  status        text not null default 'running', -- running | complete | degraded | failed
  target_count  int  not null default 50,
  slot_targets  jsonb not null default '{}',
  slot_actuals  jsonb not null default '{}',
  leads_created int  not null default 0,
  error         text,
  started_at    timestamptz not null default now(),
  finished_at   timestamptz
);
create index if not exists discovery_batches_campaign_idx
  on discovery_batches (campaign_id, started_at desc);

-- Invite ledger v2: ranking, accept detection, and the humanized message delay.
-- statuses: queued | sent | accepted | failed | skipped | expired
alter table linkedin_invites
  add column if not exists batch_id          uuid references discovery_batches(id) on delete set null,
  add column if not exists score             numeric(6,2),
  add column if not exists rank              int,
  add column if not exists accepted_at       timestamptz,
  add column if not exists accept_checked_at timestamptz,
  -- message_due_at = accepted_at + 5-10 min jitter; the dispatcher only sends
  -- once now() has passed it (never instantly - reads less bot-like).
  add column if not exists message_due_at    timestamptz;

-- Rolling-24h invite budget: every claimed attempt (sent/failed/skipped after
-- claim) carries sent_at, so counting sent_at in the window counts attempts.
create index if not exists linkedin_invites_sent_window_idx
  on linkedin_invites (campaign_id, sent_at) where sent_at is not null;
create index if not exists linkedin_invites_queue_idx
  on linkedin_invites (campaign_id, status, score desc);

-- Outreach linkage: the accepted invite a first message belongs to. The unique
-- index is the exactly-once anchor - one first message per accepted invite,
-- enforced by the database, not application logic.
alter table outreach_messages
  add column if not exists invite_id  uuid references linkedin_invites(id) on delete set null,
  add column if not exists auto_sent  boolean not null default false,
  add column if not exists send_error text;
create unique index if not exists outreach_first_message_per_invite_uidx
  on outreach_messages (invite_id) where invite_id is not null;
-- Rolling-24h message budget query.
create index if not exists outreach_messages_auto_sent_idx
  on outreach_messages (campaign_id, sent_at) where auto_sent and sent_at is not null;
