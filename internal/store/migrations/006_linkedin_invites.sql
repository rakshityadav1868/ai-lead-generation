-- 006_linkedin_invites.sql - LinkedIn connection-invitation ledger + weekly cap.
--
-- Auto-sent invitations are throttled to protect the account from a ban. The
-- linkedin_invites table is both the idempotency guard (never invite the same
-- person twice) and the source of the rolling 7-day count that enforces the cap.
-- The per-user weekly limit lives on onboarding_states, next to the LinkedIn
-- credentials it governs; it is hard-capped at 150 by a CHECK constraint so the
-- limit can only ever be lowered, never raised past LinkedIn's safe ceiling.

create table if not exists linkedin_invites (
  id           uuid primary key default gen_random_uuid(),
  campaign_id  uuid not null references campaigns(id) on delete cascade,
  user_id      uuid,
  person_id    uuid references people(id) on delete cascade,
  linkedin_url text not null,
  status       text not null default 'queued', -- queued | sent | failed | skipped
  error        text,
  sent_at      timestamptz,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  unique (campaign_id, person_id)
);
create index if not exists linkedin_invites_campaign_idx on linkedin_invites (campaign_id);
-- Drives the rolling-window budget query (count where sent_at > now() - 7 days).
create index if not exists linkedin_invites_sent_idx on linkedin_invites (campaign_id, sent_at);
-- Idempotent: a prior partial apply may have created this trigger without the
-- migration being recorded, so drop-then-create keeps re-runs from failing
-- (Postgres has no CREATE TRIGGER IF NOT EXISTS).
drop trigger if exists linkedin_invites_updated_at on linkedin_invites;
create trigger linkedin_invites_updated_at before update on linkedin_invites
  for each row execute function set_updated_at();

alter table onboarding_states
  add column if not exists linkedin_weekly_invite_limit int not null default 150
  check (linkedin_weekly_invite_limit between 1 and 150);
