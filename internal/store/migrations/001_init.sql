-- 001_init.sql - canonical GTM pipeline schema.
-- Single source of truth for every pipeline stage:
-- business analysis → campaign → planner → discovery → people → qualification
-- → outreach → agents → inbox. Analytics are always computed, never stored.

create extension if not exists pgcrypto;

-- Shared updated_at maintenance.
create or replace function set_updated_at() returns trigger as $$
begin
  new.updated_at = now();
  return new;
end;
$$ language plpgsql;

-- ────────────────────────────────────────────────────────────────────────────
-- Users (single-user today; campaigns/workspaces hang off this later)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists users (
  id         uuid primary key default gen_random_uuid(),
  email      text not null unique,
  name       text,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create trigger users_updated_at before update on users
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 1 - Business Engine (was business-profile.json)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists business_profiles (
  id                   uuid primary key default gen_random_uuid(),
  user_id              uuid references users(id) on delete cascade,
  name                 text not null,
  tagline              text,
  description          text,
  website_url          text not null,
  industry             text,
  products             jsonb not null default '[]'::jsonb,
  features             jsonb not null default '[]'::jsonb,
  pricing              jsonb not null default '[]'::jsonb,
  business_model       jsonb,
  target_customers     jsonb not null default '[]'::jsonb,
  buyer_personas       jsonb not null default '[]'::jsonb,
  target_industries    text[] not null default '{}',
  target_company_sizes text[] not null default '{}',
  competitors          text[] not null default '{}',
  technologies         text[] not null default '{}',
  pain_points          text[] not null default '{}',
  use_cases            text[] not null default '{}',
  keywords             text[] not null default '{}',
  confidence           int,
  raw                  jsonb, -- full engine output (evidence included) for fidelity
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now()
);
-- One profile per (user, website); engine re-analysis UPSERTs on this key.
create unique index if not exists business_profiles_user_site_uq
  on business_profiles (user_id, website_url) nulls not distinct;
create trigger business_profiles_updated_at before update on business_profiles
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 2 - Campaign (was campaign-config.json)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists campaigns (
  id                        uuid primary key default gen_random_uuid(),
  user_id                   uuid references users(id) on delete cascade,
  business_profile_id       uuid references business_profiles(id) on delete set null,
  name                      text not null,
  goal                      text not null default 'find_new_customers',
  industries                text[] not null default '{}',
  countries                 text[] not null default '{}',
  company_sizes             text[] not null default '{}',
  decision_maker_roles      text[] not null default '{}',
  buying_signals            text[] not null default '{}',
  search_filters            jsonb not null default '{}'::jsonb,
  exclusions                jsonb not null default '{}'::jsonb,
  communication_style       text,
  reference_companies       text[] not null default '{}',
  custom_instructions       text,
  qualification_preferences jsonb not null default '{}'::jsonb,
  status                    text not null default 'active',
  created_at                timestamptz not null default now(),
  updated_at                timestamptz not null default now()
);
create index if not exists campaigns_user_idx on campaigns (user_id);
create trigger campaigns_updated_at before update on campaigns
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 3 - Lead Search Planner (was lead-search-plan.json)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists lead_search_plans (
  id                   uuid primary key default gen_random_uuid(),
  campaign_id          uuid not null references campaigns(id) on delete cascade,
  plan_key             text not null, -- engine-generated plan_id
  business_name        text,
  goal                 text,
  generator            text, -- llm | deterministic
  strategy             text,
  search_regions       text[] not null default '{}',
  search_sources       text[] not null default '{}',
  target_industries    text[] not null default '{}',
  target_company_sizes text[] not null default '{}',
  decision_maker_roles jsonb not null default '[]'::jsonb, -- [{title, priority}]
  buying_signals       jsonb not null default '[]'::jsonb, -- weighted signals
  search_queries       jsonb not null default '[]'::jsonb, -- [{query, source, category, intent, priority}]
  prioritization_rules jsonb not null default '[]'::jsonb,
  qualification_hints  jsonb not null default '[]'::jsonb,
  filters              jsonb not null default '{}'::jsonb,
  exclusions           jsonb not null default '{}'::jsonb,
  max_companies        int,
  max_contacts         int,
  warnings             text[] not null default '{}',
  raw                  jsonb,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  unique (campaign_id, plan_key)
);
create index if not exists lead_search_plans_campaign_idx on lead_search_plans (campaign_id);
create trigger lead_search_plans_updated_at before update on lead_search_plans
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 4 - Discovery Engine (was discovery-results.json)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists companies (
  id                   uuid primary key default gen_random_uuid(),
  campaign_id          uuid not null references campaigns(id) on delete cascade,
  graph_node_id        text not null,     -- candidate_company_* node id
  source_key           text,              -- node value (e.g. LinkedIn company URL); join key for people
  name                 text not null,
  website              text,
  linkedin_url         text,
  description          text,
  about                text,
  industry             text,
  employee_count       text,
  headquarters         text,
  country              text,
  founded              text,
  company_type         text,
  business_model       text,
  specialities         text,
  technologies         text[] not null default '{}',
  products             text,
  services             text,
  confidence           int,
  source_count         int,
  status               text not null default 'discovered', -- discovered | reviewing | qualified | not_a_fit
  qualification_status text not null default 'pending',    -- pending | qualified | hot_lead | disqualified | needs_review
  properties           jsonb not null default '{}'::jsonb, -- full node properties (provenance etc.)
  discovered_at        timestamptz,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  unique (campaign_id, graph_node_id)
);
create index if not exists companies_campaign_idx on companies (campaign_id);
create index if not exists companies_campaign_status_idx on companies (campaign_id, status);
create index if not exists companies_campaign_qual_idx on companies (campaign_id, qualification_status);
create index if not exists companies_industry_idx on companies (campaign_id, industry);
create index if not exists companies_source_key_idx on companies (campaign_id, source_key);
create trigger companies_updated_at before update on companies
  for each row execute function set_updated_at();

create table if not exists company_buying_signals (
  id         uuid primary key default gen_random_uuid(),
  company_id uuid not null references companies(id) on delete cascade,
  label      text not null,
  detail     text,
  source     text,
  weight     int,
  created_at timestamptz not null default now(),
  unique (company_id, label)
);
create index if not exists company_buying_signals_company_idx on company_buying_signals (company_id);

create table if not exists company_evidence (
  id             uuid primary key default gen_random_uuid(),
  company_id     uuid not null references companies(id) on delete cascade,
  evidence_key   text, -- graph evidence node id
  page_url       text,
  page_type      text,
  snippet        text,
  nearest_heading text,
  confidence     int,
  raw            jsonb,
  created_at     timestamptz not null default now(),
  unique (company_id, evidence_key)
);
create index if not exists company_evidence_company_idx on company_evidence (company_id);

-- Graph-level provenance for a discovery run (Graph Metadata layer).
create table if not exists discovery_graphs (
  id                 uuid primary key default gen_random_uuid(),
  campaign_id        uuid not null references campaigns(id) on delete cascade,
  root_url           text,
  website_url        text,
  graph_version      text,
  crawler_version    text,
  engine_version     text,
  model_name         text,
  prompt_version     text,
  language           text,
  node_count         int not null default 0,
  relationship_count int not null default 0,
  metadata           jsonb,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now(),
  unique (campaign_id)
);
create trigger discovery_graphs_updated_at before update on discovery_graphs
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 5 - People Enrichment (was people-results.json)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists people (
  id                 uuid primary key default gen_random_uuid(),
  campaign_id        uuid not null references campaigns(id) on delete cascade,
  company_id         uuid not null references companies(id) on delete cascade,
  person_key         text not null, -- engine person id
  name               text not null,
  title              text,
  role               text,
  headline           text,
  location           text,
  linkedin_url       text,
  email              text,
  github             text,
  twitter            text,
  website            text,
  confidence         int,
  confidence_reasons text[] not null default '{}',
  reason_discovered  text,
  is_best_contact    boolean not null default false,
  status             text not null default 'discovered', -- discovered | qualified | draft_ready | contacted | replied | meeting_booked
  sources            text[] not null default '{}',
  signals            jsonb not null default '[]'::jsonb,
  enrichment         jsonb,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now(),
  unique (company_id, person_key)
);
create index if not exists people_campaign_idx on people (campaign_id);
create index if not exists people_company_idx on people (company_id);
create index if not exists people_email_idx on people (email);
create index if not exists people_status_idx on people (campaign_id, status);
create trigger people_updated_at before update on people
  for each row execute function set_updated_at();

create table if not exists person_contacts (
  id         uuid primary key default gen_random_uuid(),
  person_id  uuid not null references people(id) on delete cascade,
  type       text not null,  -- linkedin | email | github | twitter | personal_website | company_profile
  value      text not null,
  status     text not null default 'verified', -- verified | inferred | unavailable
  confidence int,
  sources    text[] not null default '{}',
  created_at timestamptz not null default now(),
  unique (person_id, type, value)
);
create index if not exists person_contacts_person_idx on person_contacts (person_id);

create table if not exists person_evidence (
  id             uuid primary key default gen_random_uuid(),
  person_id      uuid not null references people(id) on delete cascade,
  source         text,
  evidence_type  text,
  url            text,
  matched_text   text,
  confidence     int,
  parser_version text,
  extracted_at   timestamptz,
  created_at     timestamptz not null default now()
);
create index if not exists person_evidence_person_idx on person_evidence (person_id);

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 6 - Qualification (was qualified-leads.json)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists qualifications (
  id                     uuid primary key default gen_random_uuid(),
  campaign_id            uuid not null references campaigns(id) on delete cascade,
  company_id             uuid not null references companies(id) on delete cascade,
  best_contact_id        uuid references people(id) on delete set null,
  decision               text not null, -- QUALIFIED | HOT_LEAD | DISQUALIFIED | NEEDS_REVIEW ...
  confidence             int,
  company_score          int,
  people_score           int,
  overall_score          int,
  qualification_score    int,
  decision_maker_quality text,
  buying_signals         text[] not null default '{}',
  negative_signals       text[] not null default '{}',
  matched_dimensions     text[] not null default '{}',
  failed_dimensions      text[] not null default '{}',
  missing_dimensions     text[] not null default '{}',
  risk_factors           text[] not null default '{}',
  missing_information    text[] not null default '{}',
  reasoning              text,
  outreach_context       text,
  ai_summary             text,
  explanation            jsonb, -- full LeadExplanation
  needs_human_review     boolean not null default false,
  decided_at             timestamptz not null default now(),
  raw                    jsonb,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  unique (campaign_id, company_id)
);
create index if not exists qualifications_campaign_idx on qualifications (campaign_id);
create index if not exists qualifications_decision_idx on qualifications (campaign_id, decision);
create trigger qualifications_updated_at before update on qualifications
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 7 - Outreach
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists outreach_messages (
  id                    uuid primary key default gen_random_uuid(),
  campaign_id           uuid not null references campaigns(id) on delete cascade,
  qualification_id      uuid references qualifications(id) on delete set null,
  company_id            uuid references companies(id) on delete cascade,
  person_id             uuid references people(id) on delete set null,
  draft_key             text, -- engine draft id
  channel               text not null default 'email', -- email | linkedin
  subject               text,
  email_body            text,
  linkedin_message      text,
  follow_ups            jsonb not null default '[]'::jsonb,
  personalization_notes text[] not null default '{}',
  talking_points        text[] not null default '{}',
  evidence              jsonb not null default '[]'::jsonb,
  draft                 jsonb, -- full generated draft
  status                text not null default 'pending_approval', -- pending_approval | approved | rejected | sent | replied
  review_note           text,
  model                 text,
  generated_at          timestamptz,
  approved_at           timestamptz,
  sent_at               timestamptz,
  replied_at            timestamptz,
  created_at            timestamptz not null default now(),
  updated_at            timestamptz not null default now()
);
create unique index if not exists outreach_messages_draft_key_uq
  on outreach_messages (campaign_id, draft_key) where draft_key is not null;
create index if not exists outreach_campaign_status_idx on outreach_messages (campaign_id, status);
create index if not exists outreach_person_idx on outreach_messages (person_id);
create index if not exists outreach_company_idx on outreach_messages (company_id);
create trigger outreach_messages_updated_at before update on outreach_messages
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 8 - Agents (one autonomous agent per campaign)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists agents (
  id                  uuid primary key default gen_random_uuid(),
  campaign_id         uuid not null references campaigns(id) on delete cascade,
  name                text not null,
  status              text not null default 'running', -- running | paused | stopped
  healthy             boolean not null default true,
  health_note         text,
  last_run_at         timestamptz,
  next_run_at         timestamptz,
  companies_processed int not null default 0,
  contacts_found      int not null default 0,
  qualified_count     int not null default 0,
  drafts_generated    int not null default 0,
  replies_count       int not null default 0,
  meetings_count      int not null default 0,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  unique (campaign_id)
);
create trigger agents_updated_at before update on agents
  for each row execute function set_updated_at();

-- ────────────────────────────────────────────────────────────────────────────
-- Layer 9 - Inbox (conversations + messages)
-- ────────────────────────────────────────────────────────────────────────────
create table if not exists conversations (
  id              uuid primary key default gen_random_uuid(),
  campaign_id     uuid not null references campaigns(id) on delete cascade,
  company_id      uuid references companies(id) on delete set null,
  person_id       uuid references people(id) on delete set null,
  outreach_id     uuid references outreach_messages(id) on delete set null,
  channel         text not null default 'email', -- email | linkedin
  subject         text,
  status          text not null default 'open',  -- open | replied | closed | meeting_booked
  external_id     text, -- provider thread/conversation id (Gmail, LinkedIn, …)
  last_message_at timestamptz,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now()
);
create index if not exists conversations_campaign_idx on conversations (campaign_id);
create index if not exists conversations_person_idx on conversations (person_id);
create trigger conversations_updated_at before update on conversations
  for each row execute function set_updated_at();

create table if not exists conversation_messages (
  id              uuid primary key default gen_random_uuid(),
  conversation_id uuid not null references conversations(id) on delete cascade,
  direction       text not null, -- outbound | inbound
  sender          text,
  recipient       text,
  body            text,
  sent_at         timestamptz not null default now(),
  raw             jsonb,
  created_at      timestamptz not null default now()
);
create index if not exists conversation_messages_conv_idx on conversation_messages (conversation_id, sent_at);

-- Layer 10 - Analytics: intentionally no tables. Always computed from the above.
