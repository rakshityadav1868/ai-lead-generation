-- 014_user_outbound_locale.sql - per-user timezone + proxy geo (never global).
-- Safe if 013 already added these columns (IF NOT EXISTS).

alter table onboarding_states
  add column if not exists outbound_timezone text,
  add column if not exists proxy_country text,
  add column if not exists client_ip_hint text;
