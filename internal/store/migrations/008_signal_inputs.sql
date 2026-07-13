-- Signal inputs for intent-based discovery.
--
-- competitor_urls: competitor LinkedIn company pages whose post engagers are
--   high-intent leads (drives the competitor-post-engagement signal).
-- pain_keywords:   pain-point phrases whose public posters are high-intent leads
--   (drives the public-pain-post signal).
--
-- These are POSITIVE signal sources, distinct from campaigns.exclusions (which
-- filters leads out). Onboarding collected competitors into exclusions.companies
-- previously; they now have a dedicated home so discovery can read them cleanly.

alter table campaigns add column if not exists competitor_urls text[] not null default '{}';
alter table campaigns add column if not exists pain_keywords   text[] not null default '{}';
