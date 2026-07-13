-- 009_linkedin_signals.sql — Always-on Watcher signal store + job queue.
--
-- linkedin_signals: findings written the instant the Watcher sees them.
--   icp_match is set at write-time by a cheap rule filter; only true rows
--   are shown in the Agent feed / voyager provider reader.
-- watcher_jobs: work items registered at launch (competitors, keywords, etc.).

create table if not exists linkedin_signals (
  id                  uuid primary key default gen_random_uuid(),
  campaign_id         uuid not null references campaigns(id) on delete cascade,
  signal_kind         text not null,
  person_linkedin_url text not null default '',
  person_name         text not null default '',
  person_title        text not null default '',
  company_domain      text not null default '',
  company_name        text not null default '',
  source_url          text not null default '',
  text_snippet        text not null default '',
  icp_match           boolean not null default false,
  observed_at         timestamptz not null default now(),
  created_at          timestamptz not null default now()
);

create index if not exists linkedin_signals_campaign_icp_idx
  on linkedin_signals (campaign_id, icp_match, observed_at desc);

create index if not exists linkedin_signals_kind_idx
  on linkedin_signals (campaign_id, signal_kind);

create unique index if not exists linkedin_signals_dedupe_idx
  on linkedin_signals (campaign_id, signal_kind, person_linkedin_url, source_url)
  where person_linkedin_url <> '';

create table if not exists watcher_jobs (
  id              uuid primary key default gen_random_uuid(),
  campaign_id     uuid not null references campaigns(id) on delete cascade,
  job_kind        text not null,
  target_url      text not null default '',
  target_keyword  text not null default '',
  status          text not null default 'pending',
  last_polled_at  timestamptz,
  payload         jsonb not null default '{}',
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now()
);

create index if not exists watcher_jobs_claim_idx
  on watcher_jobs (status, last_polled_at nulls first);

create index if not exists watcher_jobs_campaign_idx
  on watcher_jobs (campaign_id, job_kind);

-- Optional per-user Voyager session cookie (li_at) collected at onboarding.
alter table onboarding_states
  add column if not exists linkedin_li_at text;
