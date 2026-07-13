-- Layer 7 — Agent lead-sourcing scheduler.
-- When leads_sourcing_enabled is true and the agent is running, a background
-- scheduler re-runs discovery on a fixed interval (next_run_at drives when).
-- Turning it off stops the automatic runs. next_run_at / last_run_at already
-- exist from 001; this only adds the on/off switch.
alter table agents
  add column if not exists leads_sourcing_enabled boolean not null default true;
