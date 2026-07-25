-- 019_onboarding_questions.sql - who the user is, asked once during onboarding.
--
-- These describe the PERSON and their team, not the campaign: their role, team
-- size, and what they want out of the product. Targeting comes from the ICP;
-- these shape positioning — a solo founder and a 200-person sales org selling
-- the same product need different framing. Mirrors Omentir's
-- workspace.onboarding (source / role / companySize / goal).

alter table onboarding_states
  add column if not exists q_source       text,
  add column if not exists q_role         text,
  add column if not exists q_company_size text,
  add column if not exists q_goal         text;
