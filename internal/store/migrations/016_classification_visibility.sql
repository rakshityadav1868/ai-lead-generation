-- 016_classification_visibility.sql
-- Phases 2–4: link campaign companies to global classification, per-campaign
-- ICP filter, hide/unhide visibility, override events for learning.

-- Stable id used by companyclass.ResolveID (plat:/dom:/name:).
ALTER TABLE companies
    ADD COLUMN IF NOT EXISTS class_company_id TEXT;

CREATE INDEX IF NOT EXISTS companies_class_company_id_idx
    ON companies (class_company_id)
    WHERE class_company_id IS NOT NULL AND class_company_id <> '';

-- Buyer-side ICP filter (optional dimensions; empty = permissive).
-- Shape mirrors companyclass.ICPFilter JSON.
ALTER TABLE campaigns
    ADD COLUMN IF NOT EXISTS classification_icp JSONB NOT NULL DEFAULT '{}'::jsonb;

-- When true (Phase 3 default), non-matching leads are hidden at list/query time.
ALTER TABLE campaigns
    ADD COLUMN IF NOT EXISTS classification_filter_enabled BOOLEAN NOT NULL DEFAULT true;

-- Per-person visibility overrides (auto hide + user unhide/hide).
CREATE TABLE IF NOT EXISTS lead_visibility (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id  UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    person_id    UUID NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    state        TEXT NOT NULL DEFAULT 'visible',
    -- visible | auto_hidden | hidden | unhidden
    reason       TEXT NOT NULL DEFAULT '',
    rule         TEXT NOT NULL DEFAULT '',
    source       TEXT NOT NULL DEFAULT 'system', -- system | user
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (campaign_id, person_id)
);

CREATE INDEX IF NOT EXISTS lead_visibility_campaign_state_idx
    ON lead_visibility (campaign_id, state);

CREATE TRIGGER lead_visibility_updated_at
    BEFORE UPDATE ON lead_visibility
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Phase 4: every user override (unhide / force hide) for learning.
CREATE TABLE IF NOT EXISTS classification_override_events (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID REFERENCES users(id) ON DELETE SET NULL,
    campaign_id      UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    person_id        UUID REFERENCES people(id) ON DELETE SET NULL,
    class_company_id TEXT,
    match_rule       TEXT NOT NULL DEFAULT '',
    match_reason     TEXT NOT NULL DEFAULT '',
    action           TEXT NOT NULL, -- unhide | force_hide
    classification   JSONB,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS classification_override_events_campaign_idx
    ON classification_override_events (campaign_id, created_at DESC);

CREATE INDEX IF NOT EXISTS classification_override_events_rule_idx
    ON classification_override_events (match_rule, created_at DESC);
