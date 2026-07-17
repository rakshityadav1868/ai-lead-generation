-- 013_unipile_connect.sql - Platform-side Unipile; users only connect LinkedIn.
-- Unipile API key lives in server env. Per-user we store the Unipile account_id
-- returned by Hosted Auth (user never sees Unipile credentials).

alter table onboarding_states
  add column if not exists unipile_account_id text,
  add column if not exists unipile_connected_at timestamptz,
  -- Per-user locale for human send windows (IANA, e.g. America/New_York).
  -- NEVER a global product TZ - each user keeps their own clock.
  add column if not exists outbound_timezone text,
  -- ISO 3166-1 alpha-2 for Unipile per-account residential proxy country.
  -- Prevents all tenants sharing one exit IP/region (LinkedIn cluster risk).
  add column if not exists proxy_country text,
  -- User's public IP at Connect time (hint for Unipile proxy geo). Not used as a shared pool.
  add column if not exists client_ip_hint text;

create index if not exists onboarding_states_unipile_account_idx
  on onboarding_states (unipile_account_id)
  where unipile_account_id is not null and btrim(unipile_account_id) <> '';

-- Safer default weekly invite ceiling for new rows (existing rows keep their value).
-- Hard product caps remain: 10 invites/window, 11 rolling-24h, 11 messages/24h.
alter table onboarding_states
  alter column linkedin_weekly_invite_limit set default 70;
