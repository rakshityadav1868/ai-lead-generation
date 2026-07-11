-- 003_onboarding.sql — onboarding wizard state, async backend jobs, and the
-- AI-generated campaign strategy/ICP payloads produced during onboarding.

-- Campaign strategy (Step 2 output: campaign strategy, message strategy, offer
-- positioning, personas, buying journey) and the AI-generated ICP (Step 3).
alter table campaigns add column if not exists strategy jsonb;
alter table campaigns add column if not exists icp jsonb;

-- Per-user onboarding pointer. The wizard resumes from current_step; the
-- referenced profile/campaign are the rows being configured.
create table if not exists onboarding_states (
  user_id             uuid primary key references users(id) on delete cascade,
  current_step        text not null default 'business', -- business | goals | icp | plan | discovery | launch | done
  business_profile_id uuid references business_profiles(id) on delete set null,
  campaign_id         uuid references campaigns(id) on delete set null,
  completed_at        timestamptz,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now()
);
create trigger onboarding_states_updated_at before update on onboarding_states
  for each row execute function set_updated_at();

-- Async backend jobs the onboarding UI polls. Each row is one pipeline stage
-- execution (crawl+analysis, strategy synthesis, planning, discovery, launch).
create table if not exists onboarding_jobs (
  id          uuid primary key default gen_random_uuid(),
  user_id     uuid references users(id) on delete cascade,
  campaign_id uuid references campaigns(id) on delete cascade,
  kind        text not null, -- business_analysis | campaign_suggest | campaign_strategy | icp_generate | plan_generate | discovery | agent_launch
  status      text not null default 'queued', -- queued | running | done | error
  stage       text,          -- machine key of the currently running stage
  stage_label text,          -- human-readable progress line shown in the UI
  progress    int not null default 0, -- 0..100
  stages      jsonb not null default '[]'::jsonb, -- [{key, label, status}]
  result      jsonb,
  error       text,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);
create index if not exists onboarding_jobs_user_idx on onboarding_jobs (user_id, created_at desc);
create index if not exists onboarding_jobs_campaign_kind_idx on onboarding_jobs (campaign_id, kind, created_at desc);
create trigger onboarding_jobs_updated_at before update on onboarding_jobs
  for each row execute function set_updated_at();
