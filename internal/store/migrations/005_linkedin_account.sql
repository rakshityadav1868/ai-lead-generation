-- 005_linkedin_account.sql — Adds LinkedIn email & password columns to
-- onboarding_states so credentials persist in the database instead of the
-- local .env file (which is unreachable on serverless / multi-user deploys).
alter table onboarding_states add column if not exists linkedin_email    text;
alter table onboarding_states add column if not exists linkedin_password text;
