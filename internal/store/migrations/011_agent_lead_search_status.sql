-- Lead-search UI banner: voyagerwatcher -batch sets status to 'searching'
-- while the 14h warm-lead run is active, then back to 'idle' when finished.
-- Frontend polls this to show a small "Searching leads" toast at the top.
alter table agents
  add column if not exists lead_search_status text not null default 'idle',
  add column if not exists lead_search_started_at timestamptz;

comment on column agents.lead_search_status is
  'idle | searching - UI toast while voyager batch finds warm leads';
